import { routedRulesFixture, rulesFixture } from './fixtures/api.ts';
import { heading, shoot } from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';

// Screenshots of the lists in Settings and of the routing rules in the rule editor, in both
// languages and themes.

test.describe('screenshots', { tag: '@screenshots' }, () => {
	for (const [viewport, label] of [
		[{ width: 1280, height: 800 }, 'desktop'],
		[{ width: 375, height: 812 }, 'mobile']
	] as const) {
		test(`${label} lists and routing rules in en light and zh dark`, async ({ page, api }) => {
			api.rules = structuredClone([...rulesFixture, ...routedRulesFixture]);
			await page.setViewportSize(viewport);
			await page.goto('/#/settings/lists');
			await expect(page.locator('[data-list]')).toHaveCount(2);
			await shoot(page, `${label}-lists-en-light`);
			await page.goto('/#/rules/home');
			await expect(heading(page)).toHaveText('home');
			await expect(page.locator('[data-route]')).toHaveCount(4);
			await shoot(page, `${label}-routing-en-light`);

			await page.goto('/?lang=zh#/settings/lists');
			await page.evaluate(() => localStorage.setItem('jumpway.theme', 'dark'));
			await page.reload();
			await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
			await expect(page.locator('[data-list]')).toHaveCount(2);
			await shoot(page, `${label}-lists-zh-dark`);
			await page.goto('/?lang=zh#/rules/home');
			await expect(heading(page)).toHaveText('home');
			await expect(page.locator('[data-route]')).toHaveCount(4);
			await shoot(page, `${label}-routing-zh-dark`);
		});
	}
});
