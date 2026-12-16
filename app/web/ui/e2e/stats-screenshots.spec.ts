import type { Page } from '@playwright/test';
import {
	expectConnectionsFit,
	expectMetricsFit,
	expectNoDocumentOverflow
} from './fixtures/statsLayout.ts';
import { connectionRows, FIXED_NOW, hostRows, ruleRows } from './fixtures/statsPage.ts';
import { expect, test } from './fixtures/test.ts';

// Screenshots of the statistics, hosts and connections pages in both languages and themes.

test.describe('screenshots', { tag: '@screenshots' }, () => {
	// #main scrolls on its own, so a shot covers the viewport; `scroll` moves #main first to show
	// the lower part of an expanded item.
	const shoot = async (page: Page, name: string, scroll = 0) => {
		const path = test.info().outputPath(name + '.png');
		await page.evaluate((top) => {
			for (const element of document.querySelectorAll('.overflow-x-auto')) element.scrollLeft = 0;
			document.getElementById('main')!.scrollTop = top;
		}, scroll);
		await page.screenshot({ path, animations: 'disabled' });
		test.info().attach(name, { path, contentType: 'image/png' });
		await expectNoDocumentOverflow(page, name);
	};

	for (const [viewport, label] of [
		[{ width: 1280, height: 800 }, 'desktop'],
		[{ width: 375, height: 812 }, 'mobile']
	] as const) {
		test(`${label} statistics, hosts and connections in en light and zh dark`, async ({ page }) => {
			await page.clock.setFixedTime(FIXED_NOW);
			await page.setViewportSize(viewport);
			for (const [lang, theme, expand, collapse] of [
				['en', 'light', 'Expand: ', 'Collapse: '],
				['zh', 'dark', '展开: ', '收起: ']
			] as const) {
				await page.goto(`/?lang=${lang}#/stats`);
				await page.evaluate((value) => localStorage.setItem('jumpway.theme', value), theme);
				await page.reload();
				await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
				await expect(ruleRows(page)).toHaveCount(4);
				await expectMetricsFit(page, `${label}-stats-${lang}`);
				await shoot(page, `${label}-stats-${lang}-${theme}`);
				await ruleRows(page)
					.nth(0)
					.getByRole('button', { name: expand + 'office' })
					.click();
				await expect(
					ruleRows(page)
						.nth(0)
						.getByRole('button', { name: collapse + 'office' })
				).toHaveAttribute('aria-expanded', 'true');
				await expect(page.locator('[data-url]')).toHaveCount(3);
				await expectMetricsFit(page, `${label}-stats-expanded-${lang}`);
				await shoot(page, `${label}-stats-expanded-${lang}-${theme}`);
				await shoot(page, `${label}-stats-expanded-chain-${lang}-${theme}`, 480);

				await page.goto(`/?lang=${lang}#/hosts`);
				await expect(hostRows(page)).toHaveCount(4);
				await expectMetricsFit(page, `${label}-hosts-${lang}`);
				await shoot(page, `${label}-hosts-${lang}-${theme}`);
				await hostRows(page)
					.nth(1)
					.getByRole('button', { name: expand + 'bastion.example' })
					.click();
				await expect(page.locator('[data-endpoint-row]')).toHaveCount(1);
				await expectMetricsFit(page, `${label}-hosts-expanded-${lang}`);
				await shoot(page, `${label}-hosts-expanded-${lang}-${theme}`);

				await page.goto(`/?lang=${lang}#/connections`);
				await expect(connectionRows(page)).toHaveCount(4);
				await expectConnectionsFit(page, `${label}-connections-${lang}`);
				await shoot(page, `${label}-connections-${lang}-${theme}`);
				await connectionRows(page)
					.nth(2)
					.getByRole('button', { name: expand + 'example.com:443' })
					.click();
				await expect(page.locator('[id^="connection-details-"]')).toHaveCount(1);
				await expectConnectionsFit(page, `${label}-connections-expanded-${lang}`);
				await shoot(page, `${label}-connections-expanded-${lang}-${theme}`);
			}
		});
	}
});
