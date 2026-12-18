import type { Page } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { expect, test } from './fixtures/test.ts';
import { ZH_LABELS, expectNavLabelsFit, heading } from './helpers/shell.ts';

// The language and theme preferences: how they are switched, applied and kept. The language is
// JumpWay's, saved under Settings, which the tray shows too; the theme is the browser's.

// Vite may inline the brand PNGs as data URLs, so match the bitmap by its bytes, not its src.
async function expectBrandBitmap(page: Page, name: 'icon_white' | 'icon_black') {
	const expected = Array.from(
		await readFile(new URL(`../../../../icon/${name}.png`, import.meta.url))
	);
	await expect
		.poll(() =>
			page
				.locator('a[href="#/"] img')
				.first()
				.evaluate(async (img: HTMLImageElement) => {
					if (!img.complete || !img.naturalWidth) return null;
					return Array.from(new Uint8Array(await (await fetch(img.currentSrc)).arrayBuffer()));
				})
		)
		.toEqual(expected);
}

test('?lang=zh renders Chinese; the language saved under Settings persists across reloads and ?lang= still wins', async ({
	page,
	api
}) => {
	api.status.language = { current: 'en', system: 'en' };
	await page.goto('/?lang=zh#/');
	await expect(heading(page)).toHaveText('规则');
	await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN');
	await expectNavLabelsFit(page, ZH_LABELS);

	await page.goto('/#/settings/language');
	await expect(heading(page)).toHaveText('Language');
	const choices = page.getByRole('radiogroup', { name: 'Language' });
	await expect(choices.getByRole('radio', { name: 'Follow system' })).toBeChecked();
	await choices.getByRole('radio', { name: '中文' }).check();
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(heading(page)).toHaveText('语言');
	await expect(
		page.getByRole('radiogroup', { name: '语言' }).getByRole('radio', { name: '中文' })
	).toBeChecked();
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/language', body: { language: 'zh' } }
	]);
	expect(await page.evaluate(() => localStorage.getItem('jumpway.lang'))).toBe('zh');

	await page.goto('/');
	await expect(heading(page)).toHaveText('规则');
	await expect(page).toHaveTitle('规则 · JumpWay');

	await page.goto('/?lang=en#/settings/no-proxy');
	await expect(heading(page)).toHaveText('No proxy');
	await page.getByRole('link', { name: 'Rules' }).click();
	await expect(page).toHaveURL(/\?lang=en#\/$/);
	await expect(heading(page)).toHaveText('Rules');
});

test('the theme switch stamps data-theme, swaps the brand bitmap and persists', async ({
	page
}) => {
	await page.goto('/');
	const html = page.locator('html');
	await expect(html).toHaveAttribute('data-theme', /light|dark/);
	await page.getByRole('button', { name: 'Dark' }).click();
	await expect(html).toHaveAttribute('data-theme', 'dark');
	await expect(page.getByRole('button', { name: 'Dark' })).toHaveAttribute('aria-pressed', 'true');
	await expectBrandBitmap(page, 'icon_white');
	const background = await page.evaluate(
		() => getComputedStyle(document.documentElement).backgroundColor
	);
	expect(background).toBe('rgb(23, 25, 27)');
	expect(await page.evaluate(() => localStorage.getItem('jumpway.theme'))).toBe('dark');

	await page.reload();
	await expect(html).toHaveAttribute('data-theme', 'dark');
	await expectBrandBitmap(page, 'icon_white');
	await page.getByRole('button', { name: 'Light' }).click();
	await expect(html).toHaveAttribute('data-theme', 'light');
	await expectBrandBitmap(page, 'icon_black');
});
