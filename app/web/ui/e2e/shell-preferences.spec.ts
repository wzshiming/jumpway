import type { Page } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { expect, test } from './fixtures/test.ts';
import { ZH_LABELS, expectNavLabelsFit, heading } from './helpers/shell.ts';

// The language and theme preferences: how they are switched, applied and kept.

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

test('?lang=zh renders Chinese; the switch persists across reloads and ?lang= still wins', async ({
	page
}) => {
	await page.goto('/?lang=zh#/');
	await expect(heading(page)).toHaveText('规则');
	await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN');
	await expectNavLabelsFit(page, ZH_LABELS);

	await page.goto('/');
	await expect(heading(page)).toHaveText('Rules');
	await page.getByRole('button', { name: '中文' }).click();
	await expect(heading(page)).toHaveText('规则');
	await expect(page.getByRole('button', { name: '中文' })).toHaveAttribute('aria-pressed', 'true');
	expect(await page.evaluate(() => localStorage.getItem('jumpway.lang'))).toBe('zh');

	await page.reload();
	await expect(heading(page)).toHaveText('规则');
	await expect(page).toHaveTitle('规则 · JumpWay');

	await page.goto('/?lang=en#/settings/no-proxy');
	await expect(heading(page)).toHaveText('No proxy');
	await page.getByRole('button', { name: '中文' }).click();
	await expect(page).toHaveURL(/\?lang=zh#\/settings\/no-proxy$/);
	await expect(heading(page)).toHaveText('不走代理');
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
