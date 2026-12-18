import { modesFixture } from './fixtures/api.ts';
import { expect, test } from './fixtures/test.ts';
import { heading } from './helpers/shell.ts';

// What the tray and the web UI share: the proxy modes, and the language JumpWay keeps in its config.

test('the overview switches the proxy modes as the tray does, and the sidebar lists them', async ({
	page,
	api
}) => {
	api.status.modes = structuredClone(modesFixture);
	await page.goto('/');
	const panel = page.getByRole('region', { name: 'Proxy modes' });
	await expect(panel.getByLabel('Rule of System proxy')).toHaveValue('office');
	await expect(panel.getByLabel('Rule of TUN')).toHaveValue('');
	await expect(panel.getByLabel('Rule of TPROXY')).toHaveValue('lab');
	const sidebar = page.locator('aside [data-runtime-modes]');
	await expect(sidebar).toHaveText(/System proxy\s*office\s*TUN\s*Off\s*TPROXY\s*lab/);

	await panel.getByLabel('Rule of TUN').selectOption('office');
	await expect(panel.getByLabel('Rule of TPROXY')).toHaveValue('');
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/modes/tun', body: { rule: 'office' } }
	]);
	// Once up, the TUN names its interface, here as in the tray.
	api.status.rules![0] = { ...api.status.rules![0], tun: 'utun5' };
	await page.evaluate(() => window.dispatchEvent(new Event('focus')));
	await expect(panel.locator('[data-mode="tun"] [data-mode-state]')).toHaveText(/On\s*utun5/);
	await expect(sidebar).toHaveText(/TUN\s*office \(utun5\)\s*TPROXY\s*Off/);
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
