import {
	connectionRows,
	heading,
	hostRows,
	hover,
	ruleRows,
	tooltip
} from './fixtures/statsPage.ts';
import { expect, test } from './fixtures/test.ts';

// The circled question marks on the statistics pages: hover, focus, click and tap.

test('circled question marks explain the concepts: hover and focus show the definition, a click pins it without toggling the item, Escape and a click elsewhere hide it', async ({
	page
}) => {
	await page.goto('/#/stats');
	await expect(ruleRows(page)).toHaveCount(4);
	const office = ruleRows(page).nth(0);
	const toggle = office.locator('[data-header-toggle]');
	const help = office.getByRole('button', { name: 'About peak' });
	await expect(help).toHaveCount(1);
	// Hover shows the definition; leaving hides it.
	await hover(page, help);
	await expect(tooltip(page)).toHaveText(
		'Peak: the highest one-second rate seen since the statistics were last reset.'
	);
	await expect(help).toHaveAttribute('aria-describedby', 'tooltip');
	await heading(page).hover();
	await expect(tooltip(page)).toHaveCount(0);
	// A click pins it: the pointer may leave, the item does not toggle, Escape hides it and the
	// button keeps focus so Enter brings it back.
	await help.click();
	await expect(tooltip(page)).toContainText('Peak:');
	await expect(toggle).toHaveAttribute('aria-expanded', 'false');
	await heading(page).hover();
	await expect(tooltip(page)).toContainText('Peak:');
	await page.keyboard.press('Escape');
	await expect(tooltip(page)).toHaveCount(0);
	await expect(help).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(tooltip(page)).toContainText('Peak:');
	await expect(toggle).toHaveAttribute('aria-expanded', 'false');
	// Tab moves on and takes the definition with it; Shift+Tab back shows it again.
	await page.keyboard.press('Tab');
	await expect(help).not.toBeFocused();
	await expect(tooltip(page)).not.toContainText('Peak:');
	await page.keyboard.press('Shift+Tab');
	await expect(help).toBeFocused();
	await expect(tooltip(page)).toContainText('Peak:');
	// A click elsewhere hides a pinned definition without toggling the item either.
	await help.click();
	await page.mouse.click(5, 5);
	await expect(tooltip(page)).toHaveCount(0);
	await expect(toggle).toHaveAttribute('aria-expanded', 'false');
	// The heading and the other concepts are explained too, in the current language.
	await hover(page, page.getByRole('button', { name: 'About Traffic by Rule' }));
	await expect(tooltip(page)).toContainText('One item per rule');
	await hover(page, office.getByRole('button', { name: 'About Latency' }));
	await expect(tooltip(page)).toContainText('not a ping');
	await page.goto('/?lang=zh#/hosts');
	await expect(hostRows(page)).toHaveCount(4);
	await hover(page, hostRows(page).nth(1).getByRole('button', { name: '峰值（合计）说明' }));
	await expect(tooltip(page)).toContainText('上界');
});

test.describe('touch', () => {
	test.use({ viewport: { width: 375, height: 812 }, hasTouch: true, isMobile: true });

	test('on a phone a tap on a question mark pins its definition inside the item without expanding it; a tap elsewhere hides it', async ({
		page
	}) => {
		await page.goto('/#/connections');
		await expect(connectionRows(page)).toHaveCount(4);
		const item = connectionRows(page).nth(2);
		const help = item.getByRole('button', { name: 'About total' });
		await help.scrollIntoViewIfNeeded();
		await help.tap();
		await expect(tooltip(page)).toContainText('Total:');
		await expect(item.locator('[data-header-toggle]')).toHaveAttribute('aria-expanded', 'false');
		// A tap elsewhere (the heading, not the item's toggling surface) hides it.
		await heading(page).tap();
		await expect(tooltip(page)).toHaveCount(0);
		await expect(item.locator('[data-header-toggle]')).toHaveAttribute('aria-expanded', 'false');
	});
});
