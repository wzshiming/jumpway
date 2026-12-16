import { builder, cards, heading, shoot } from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';

// Screenshots of the overview, rule editor and URL builder in both languages and themes.

test.describe('screenshots', { tag: '@screenshots' }, () => {
	for (const [viewport, label] of [
		[{ width: 1280, height: 800 }, 'desktop'],
		[{ width: 375, height: 812 }, 'mobile']
	] as const) {
		test(`${label} overview, editor and builder in en light and zh dark`, async ({ page }) => {
			await page.setViewportSize(viewport);
			await page.goto('/');
			await expect(cards(page)).toHaveCount(4);
			await shoot(page, `${label}-overview-en-light`);
			await page.goto('/#/rules/office');
			await expect(heading(page)).toHaveText('office');
			await shoot(page, `${label}-editor-en-light`);
			await page
				.locator('input[id^="exit-url-"]')
				.first()
				.locator('..')
				.getByRole('button', { name: 'Build…' })
				.click();
			await expect(builder(page)).toBeVisible();
			await page.screenshot({
				path: test.info().outputPath(`${label}-builder-en-light.png`),
				animations: 'disabled'
			});
			await page.keyboard.press('Escape');

			await page.goto('/?lang=zh#/');
			await expect(cards(page)).toHaveCount(4);
			await page.evaluate(() => localStorage.setItem('jumpway.theme', 'dark'));
			await page.reload();
			await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
			await expect(cards(page)).toHaveCount(4);
			await shoot(page, `${label}-overview-zh-dark`);
			await page.goto('/?lang=zh#/rules/office');
			await expect(heading(page)).toHaveText('office');
			await shoot(page, `${label}-editor-zh-dark`);
			await page
				.locator('input[id^="exit-url-"]')
				.first()
				.locator('..')
				.getByRole('button', { name: '拼装…' })
				.click();
			await expect(builder(page)).toBeVisible();
			await page.screenshot({
				path: test.info().outputPath(`${label}-builder-zh-dark.png`),
				animations: 'disabled'
			});
		});
	}
});
