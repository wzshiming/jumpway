import { modesFixture } from './fixtures/api.ts';
import { expect, test } from './fixtures/test.ts';
import { heading } from './helpers/shell.ts';

// What the tray and the web UI share: the proxy modes, and the language JumpWay keeps in its config.

test('the rule cards switch the proxy modes as the tray does, and the sidebar lists them', async ({
	page,
	api
}) => {
	api.status.modes = structuredClone(modesFixture);
	await page.goto('/');
	const modesOf = (name: string) =>
		page.getByRole('article', { name, exact: true }).getByRole('group', { name: 'Proxy modes' });
	const office = modesOf('office');
	const mirror = modesOf('mirror');
	await expect(office.getByRole('button', { name: 'System proxy' })).toHaveAttribute(
		'aria-pressed',
		'true'
	);
	await expect(office.getByRole('button', { name: 'TUN' })).toHaveAttribute(
		'aria-pressed',
		'false'
	);
	await expect(mirror.getByRole('button', { name: 'TPROXY' })).toHaveAttribute(
		'aria-pressed',
		'true'
	);
	await expect(modesOf('db-tunnel')).toHaveCount(0);
	await expect(modesOf('lab')).toHaveCount(0);
	const sidebar = page.locator('aside [data-runtime-modes]');
	await expect(sidebar).toHaveText(/System proxy\s*office\s*TUN\s*Off\s*TPROXY\s*mirror/);

	await office.getByRole('button', { name: 'TUN' }).click();
	await expect(mirror.getByRole('button', { name: 'TPROXY' })).toHaveAttribute(
		'aria-pressed',
		'false'
	);
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/modes/tun', body: { rule: 'office' } }
	]);
	// Once up, the TUN names its interface on its toggle, as in the tray.
	api.status.rules![0] = { ...api.status.rules![0], tun: 'utun5' };
	await page.evaluate(() => window.dispatchEvent(new Event('focus')));
	await expect(office.getByRole('button', { name: /^TUN/ })).toHaveText(/TUN\s*utun5/);
	await expect(sidebar).toHaveText(/TUN\s*office \(utun5\)\s*TPROXY\s*Off/);

	// The toggles stay inside their card, on one row at the narrowest column.
	await page.setViewportSize({ width: 768, height: 900 });
	const row = await office.evaluate((group) => {
		const box = group.getBoundingClientRect();
		const card = group.closest('article')!.getBoundingClientRect();
		const tops = [...group.querySelectorAll('button[data-mode]')].map((b) =>
			Math.round(b.getBoundingClientRect().top)
		);
		return { inside: box.left >= card.left && box.right <= card.right, rows: new Set(tops).size };
	});
	expect(row).toEqual({ inside: true, rows: 1 });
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
