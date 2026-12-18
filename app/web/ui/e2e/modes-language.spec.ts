import type { Locator } from '@playwright/test';
import { modesFixture } from './fixtures/api.ts';
import { hover } from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';
import { heading } from './helpers/shell.ts';

// What the tray and the web UI share: the proxy modes, and the language JumpWay keeps in its config.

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
	await expect(office.getByRole('button', { name: 'TUN' })).toHaveAttribute(
		'aria-pressed',
		'false'
	);
	await expect(office.getByRole('button', { name: 'TPROXY' })).toHaveAttribute(
		'aria-pressed',
		'true'
	);
	// Port forwards are no proxies; a remote rule and a disabled one run none either.
	for (const name of ['mirror', 'db-tunnel', 'lab'])
		await expect(card(name).getByRole('group', { name: 'Proxy modes' })).toHaveCount(0);
	const sidebar = page.locator('aside [data-runtime-modes]');
	await expect(sidebar).toHaveText(/System proxy\s*office\s*TUN\s*Off\s*TPROXY\s*office/);

	const tun = office.getByRole('button', { name: 'TUN' });
	// A late layout shift, as the polls fill the page in, can move the toggle from under the pointer
	// and close its tip: hover again until the tip holds.
	const tipOf = (target: Locator, text: string) =>
		expect(async () => {
			await page.mouse.move(0, 0);
			await hover(page, target);
			await expect(page.locator('#tooltip')).toHaveText(text, { timeout: 1000 });
		}).toPass();
	await tipOf(tun, 'Turn on TUN through this rule, turning TPROXY off');
	await tun.click();
	await expect(office.getByRole('button', { name: 'TPROXY' })).toHaveAttribute(
		'aria-pressed',
		'false'
	);
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/modes/tun', body: { rule: 'office' } }
	]);
	// Once up, the TUN's interface is in its tooltip, as in the tray.
	api.status.rules![0] = { ...api.status.rules![0], tun: 'utun5' };
	await page.evaluate(() => window.dispatchEvent(new Event('focus')));
	await expect(tun).toHaveAttribute('data-state', 'on');
	await tipOf(tun, 'TUN: On · utun5. Click to turn it off.');
	await expect(sidebar).toHaveText(/TUN\s*office \(utun5\)\s*TPROXY\s*Off/);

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

test('the sidebar switches the kill switch beside the modes, as the tray does', async ({
	page,
	api
}) => {
	api.status.modes = structuredClone(modesFixture);
	api.status.kill_switch = { supported: true, enabled: false };
	await page.goto('/');
	const sidebar = page.locator('aside');
	const kill = sidebar.getByRole('switch', { name: 'Kill switch' });
	await expect(kill).not.toBeChecked();
	await expect(sidebar.locator('[data-kill-switch] [data-state]')).toHaveText('Off');
	await kill.click();
	await expect(kill).toBeChecked();
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/kill-switch', body: { enabled: true } }
	]);
	// While TPROXY is not up, it blocks what TPROXY would capture.
	api.status.kill_switch = { ...api.status.kill_switch, blocking: true };
	await page.evaluate(() => window.dispatchEvent(new Event('focus')));
	await expect(sidebar.locator('[data-kill-switch] [data-state]')).toHaveText('Blocking');
	// It fits the sidebar's row.
	const row = await sidebar.locator('[data-kill-switch]').evaluate((element) => {
		const box = element.getBoundingClientRect();
		const panel = element.closest('aside')!.getBoundingClientRect();
		const tops = [...element.children].map((child) => {
			const rect = child.getBoundingClientRect();
			return Math.round(rect.top + rect.height / 2);
		});
		return {
			inside: box.left >= panel.left && box.right <= panel.right,
			centers: Math.max(...tops) - Math.min(...tops) <= 2
		};
	});
	expect(row).toEqual({ inside: true, centers: true });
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
