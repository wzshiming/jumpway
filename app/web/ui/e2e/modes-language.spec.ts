import type { Locator } from '@playwright/test';
import { modesFixture } from './fixtures/api.ts';
import { hover } from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';
import { heading } from './helpers/shell.ts';

// What the tray and the web UI share: the proxy modes, the language JumpWay keeps in its config, and
// whether it launches at startup.

test('a proxy rule’s card switches the proxy modes from its footer as the tray does, and the sidebar lists them', async ({
	page,
	api
}) => {
	api.status.modes = structuredClone(modesFixture);
	await page.goto('/');
	const card = (name: string) => page.getByRole('article', { name, exact: true });
	const office = card('office').getByRole('group', { name: 'Proxy modes' });
	await expect(office.getByRole('button', { name: 'System proxy' })).toHaveAttribute(
		'aria-pressed',
		'true'
	);
	const transparent = office.getByRole('button', { name: 'Transparent proxy' });
	await expect(transparent).toHaveAttribute('aria-pressed', 'true');
	await expect(office.getByRole('button')).toHaveCount(2);
	// Port forwards are no proxies; a remote rule and a disabled one run none either.
	for (const name of ['mirror', 'db-tunnel', 'lab'])
		await expect(card(name).getByRole('group', { name: 'Proxy modes' })).toHaveCount(0);
	const sidebar = page.locator('aside [data-runtime-modes]');
	await expect(sidebar).toHaveText(/System proxy\s*office\s*Transparent proxy\s*office/);

	// A late layout shift, as the polls fill the page in, can move the toggle from under the pointer
	// and close its tip: hover again until the tip holds.
	const tipOf = (target: Locator, text: string) =>
		expect(async () => {
			await page.mouse.move(0, 0);
			await hover(page, target);
			await expect(page.locator('#tooltip')).toHaveText(text, { timeout: 1000 });
		}).toPass();
	await tipOf(transparent, 'Transparent proxy: Starting. Click to turn it off.');
	await transparent.click();
	await expect(transparent).toHaveAttribute('aria-pressed', 'false');
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/modes/transparent-proxy', body: { rule: '' } }
	]);
	// Off keeps the share of the traffic, the rule alone is cleared.
	expect(api.capture).toEqual({ mode: 'tun' });
	await tipOf(transparent, 'Turn on Transparent proxy through this rule');
	await expect(sidebar).toHaveText(/Transparent proxy\s*Off/);

	// On again, with the TUN beside the TPROXY entry: what each runs on is in its tooltip, as in the tray.
	await transparent.click();
	await expect(transparent).toHaveAttribute('aria-pressed', 'true');
	api.status.rules![0] = { ...api.status.rules![0], tun: 'utun5', tproxy: 'iptables' };
	// A refresh right after the one of the click may be skipped: ask again until the status shows.
	await expect(async () => {
		await page.evaluate(() => window.dispatchEvent(new Event('focus')));
		await expect(transparent).toHaveAttribute('data-state', 'on', { timeout: 1000 });
	}).toPass();
	await tipOf(transparent, 'Transparent proxy: On · utun5 + iptables. Click to turn it off.');
	await expect(sidebar).toHaveText(/Transparent proxy\s*office \(utun5 \+ iptables\)/);

	// The toggles and the rule's actions share one row inside the card, at the narrowest column too.
	for (const width of [1280, 768, 375]) {
		await page.setViewportSize({ width, height: 900 });
		const row = await office.evaluate((group) => {
			const actions = group.parentElement!;
			const card = group.closest('article')!.getBoundingClientRect();
			const tops = [...actions.querySelectorAll('a, button')].map((b) =>
				Math.round(b.getBoundingClientRect().top)
			);
			const box = actions.getBoundingClientRect();
			return { inside: box.left >= card.left && box.right <= card.right, rows: new Set(tops).size };
		});
		expect(row, `${width}px`).toEqual({ inside: true, rows: 1 });
	}
});

test('the page follows the language the tray chooses, and the Language settings change the tray’s', async ({
	page,
	api
}) => {
	api.status.language = { current: 'zh', setting: 'zh', system: 'en' };
	await page.goto('/#/settings/language');
	await expect(heading(page)).toHaveText('语言');
	const choices = page.getByRole('radiogroup', { name: '语言' });
	await expect(choices.getByRole('radio', { name: '中文' })).toBeChecked();
	await expect(page.locator('[data-language-option="system"]')).toContainText('系统语言为 English');

	await choices.getByRole('radio', { name: '跟随系统' }).check();
	await page.getByRole('button', { name: '保存并应用' }).click();
	await expect(heading(page)).toHaveText('Language');
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/language', body: { language: '' } }
	]);
	await expect(
		page.getByRole('radiogroup', { name: 'Language' }).getByRole('radio', { name: 'Follow system' })
	).toBeChecked();

	// The tray chooses Chinese: the page, and the form, follow once the page looks again.
	api.status.language = { current: 'zh', setting: 'zh', system: 'en' };
	await page.evaluate(() => window.dispatchEvent(new Event('focus')));
	await expect(heading(page)).toHaveText('语言');
	await expect(choices.getByRole('radio', { name: '中文' })).toBeChecked();
	await page.reload();
	await expect(heading(page)).toHaveText('语言');
});

test('the Launch at startup settings install and remove the service the tray’s item does', async ({
	page,
	api
}) => {
	api.status.startup = { supported: true, enabled: false };
	await page.goto('/#/settings/startup');
	await expect(heading(page)).toHaveText('Launch at startup');
	const toggle = page.getByRole('switch', { name: 'Launch JumpWay at startup' });
	await expect(toggle).not.toBeChecked();

	await toggle.check();
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(page.getByText('Unsaved changes')).toHaveCount(0);
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/startup', body: { enabled: true } }
	]);
	expect(api.status.startup).toEqual({ supported: true, enabled: true });
	await expect(toggle).toBeChecked();

	// The tray removes it: the form follows once the page looks again.
	api.status.startup = { supported: true, enabled: false };
	await page.evaluate(() => window.dispatchEvent(new Event('focus')));
	await expect(toggle).not.toBeChecked();
});
