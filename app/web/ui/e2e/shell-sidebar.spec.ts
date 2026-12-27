import type { Page } from '@playwright/test';
import { expect, test } from './fixtures/test.ts';
import { EN_LABELS, expectNavLabelsFit, heading, nav } from './helpers/shell.ts';

// The sidebar: its links, the icon rail on desktop and the drawer on mobile.

test('sidebar links use current routes and unknown addresses return home', async ({ page }) => {
	await page.goto('/');
	await expectNavLabelsFit(page, EN_LABELS);
	await nav(page).getByRole('link', { name: 'Traffic by Rule' }).click();
	await expect(page).toHaveURL(/#\/stats$/);
	await expect(heading(page)).toHaveText('Traffic by Rule');
	await expect(nav(page).locator('a[aria-current="page"]')).toHaveAttribute('href', '#/stats');
	await expect(page).toHaveTitle('Traffic by Rule · JumpWay');

	for (const route of [
		'web-ui',
		'no-proxy',
		'stats/rules',
		'stats/connections',
		'rules',
		'nowhere'
	]) {
		await page.goto(`/#/${route}?rule=office`);
		await expect(page).toHaveURL(/#\/$/);
		await expect(heading(page)).toHaveText('Rules');
		await expect(nav(page).locator('a[aria-current="page"]')).toHaveAttribute('href', '#/');
	}

	// Each editor finishes loading before the next navigation, which would abort its requests.
	await page.goto('/#/rules/office');
	await expect(heading(page)).toHaveText('office');
	await expect(nav(page).locator('a[aria-current="page"]')).toHaveAttribute('href', '#/');
	await expect(page.locator('#rule-name')).toHaveValue('office');
	await expect(page.locator('main [aria-busy="true"]')).toHaveCount(0);
	await page.goto('/#/new');
	await expect(heading(page)).toHaveText('New rule');
	await expect(nav(page).locator('a[aria-current="page"]')).toHaveAttribute('href', '#/');
	await expect(page.locator('#rule-name')).toBeVisible();
	await expect(page.locator('main [aria-busy="true"]')).toHaveCount(0);

	await page.goto('/#/nowhere');
	await expect(page).toHaveURL(/#\/$/);
	await expect(heading(page)).toHaveText('Rules');
});

test('desktop sidebar becomes a persistent icon rail with working preferences', async ({
	page,
	api
}) => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/');
	const aside = page.locator('aside');
	const main = page.getByRole('main');
	await expect.poll(async () => (await aside.boundingBox())?.width).toBe(224);
	const initialMainWidth = (await main.boundingBox())!.width;
	await page.getByRole('button', { name: 'Collapse sidebar', exact: true }).click();
	const expand = page.getByRole('button', { name: 'Expand sidebar', exact: true });
	await expect(expand).toBeFocused();
	await expect(expand).toHaveAttribute('aria-expanded', 'false');
	await expect.poll(async () => (await aside.boundingBox())?.width).toBe(64);
	expect((await main.boundingBox())!.width).toBe(initialMainWidth + 160);
	expect(await page.evaluate(() => localStorage.getItem('jumpway.sidebarCollapsed'))).toBe('true');
	await expect(nav(page).getByRole('link')).toHaveCount(26);
	const connections = nav(page).getByRole('link', { name: 'Connections', exact: true });
	await connections.focus();
	await expect(page.locator('#tooltip')).toHaveText('Connections');
	await connections.click();
	await expect(heading(page)).toHaveText('Connections');
	await expect(nav(page).locator('a[aria-current="page"]')).toHaveAttribute(
		'href',
		'#/connections'
	);
	await page.reload();
	await expect.poll(async () => (await aside.boundingBox())?.width).toBe(64);

	const preferences = aside.getByRole('button', { name: 'Preferences', exact: true });
	const popup = page.locator('#preferences-menu');
	await preferences.click();
	await expect(popup).toBeVisible();
	await expect(preferences).toHaveAttribute('aria-expanded', 'true');
	await page.setViewportSize({ width: 1024, height: 600 });
	await expect
		.poll(async () => {
			const box = (await popup.boundingBox())!;
			return box.y >= 8 && box.y + box.height <= 592 && box.x + box.width <= 1016;
		})
		.toBe(true);
	await page.screenshot({
		path: test.info().outputPath('collapsed-sidebar-preferences.png'),
		animations: 'disabled'
	});
	await page.setViewportSize({ width: 1280, height: 800 });
	await popup.getByRole('button', { name: 'Dark', exact: true }).click();
	await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
	// The language is JumpWay's: chosen in the tray, it reaches the page with the next status.
	api.status.language = { current: 'zh', setting: 'zh', system: 'en' };
	await page.evaluate(() => window.dispatchEvent(new Event('focus')));
	await expect(heading(page)).toHaveText('活动连接');
	await page.keyboard.press('Escape');
	await expect(popup).not.toBeVisible();
	await expect(aside.locator('button[popovertarget="preferences-menu"]')).toHaveAttribute(
		'aria-expanded',
		'false'
	);
	await expect(aside.locator('ul[aria-label] a[href="/swaggerui/"]')).toBeVisible();
	await aside.locator('button[popovertarget="preferences-menu"]').click();
	await expect(popup).toBeVisible();
	await popup.getByRole('button', { name: '深色', exact: true }).focus();
	await page.keyboard.press('Tab');
	await expect(popup).not.toBeVisible();
	await page.screenshot({
		path: test.info().outputPath('collapsed-sidebar-zh-dark.png'),
		animations: 'disabled'
	});

	await page.setViewportSize({ width: 375, height: 812 });
	await expect(aside).toHaveCount(0);
	await page.getByRole('button', { name: '打开导航', exact: true }).click();
	await expect(page.locator('#navigation-drawer')).toBeVisible();
	await expect(page.locator('#navigation-drawer nav')).toContainText('活动连接');
	await page.keyboard.press('Escape');
	await page.setViewportSize({ width: 1024, height: 600 });
	await expect.poll(async () => (await aside.boundingBox())?.width).toBe(64);
	await aside.locator('a[href="/swaggerui/"]').scrollIntoViewIfNeeded();
	await expect(aside.locator('a[href="/swaggerui/"]')).toBeVisible();
	await expect(page.locator('#navigation-drawer[open]')).toHaveCount(0);
	await page.getByRole('button', { name: '展开侧边栏', exact: true }).click();
	await expect.poll(async () => (await aside.boundingBox())?.width).toBe(224);
	await expect(nav(page)).toContainText('活动连接');
});

// JW_SHOTS=1 saves review screenshots of the sidebar states under /tmp.
const shot = (page: Page, name: string) =>
	process.env.JW_SHOTS
		? page.screenshot({ path: `/tmp/jw-polish-s2-shots/${name}.png`, animations: 'disabled' })
		: undefined;

test('the sidebar clamps the runtime error to three lines until it is clicked open', async ({
	page
}) => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/');
	const aside = page.locator('aside');
	const error = aside.locator('button[aria-expanded]', { hasText: 'invalid proxy URL' });
	const fits = () => aside.evaluate((element) => element.scrollWidth <= element.clientWidth);
	await expect(error).toHaveAttribute('aria-expanded', 'false');
	// text-xs lines are 16px tall: three of them and nothing more.
	const clamped = (await error.boundingBox())!.height;
	expect(clamped).toBeLessThan(3 * 16 + 6);
	expect(await fits()).toBe(true);

	await error.click();
	await expect(error).toHaveAttribute('aria-expanded', 'true');
	await expect(error).toBeFocused();
	await expect.poll(async () => (await error.boundingBox())!.height).toBeGreaterThan(clamped);
	await expect(error).toHaveText(
		'rules[3].forward.way[0]: invalid proxy URL "socks5://xxxxx@host:bad": parse "socks5://xxxxx@host:bad": invalid port ":bad" after host (e.g. socks5://host:1080)'
	);
	expect(await error.evaluate((element) => element.scrollHeight <= element.clientHeight + 1)).toBe(
		true
	);
	expect(await fits()).toBe(true);
	await shot(page, 'sidebar-error-expanded');

	await error.click();
	await expect(error).toHaveAttribute('aria-expanded', 'false');
	await expect.poll(async () => (await error.boundingBox())!.height).toBe(clamped);
});

test('the sidebar toggle ends the sidebar: beside the resource links, centred in the rail, absent from the drawer', async ({
	page
}) => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/');
	const aside = page.locator('aside');
	const toggle = aside.locator('button[aria-controls="sidebar"]');
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');
	await expect(aside.locator(':scope > :first-child button')).toHaveCount(0);
	const rail = (await aside.boundingBox())!;
	const box = (await toggle.boundingBox())!;
	const github = (await aside.getByRole('link', { name: 'GitHub', exact: true }).boundingBox())!;
	expect(rail.y + rail.height - (box.y + box.height)).toBeLessThan(80);
	expect(box.x).toBeGreaterThanOrEqual(github.x + github.width);
	await shot(page, 'sidebar-1280-expanded');

	await toggle.click();
	await expect(toggle).toBeFocused();
	await expect(toggle).toHaveAttribute('aria-expanded', 'false');
	await expect.poll(async () => (await aside.boundingBox())?.width).toBe(64);
	await expect
		.poll(() =>
			aside.evaluate((element) => {
				const button = element.querySelector('button[aria-controls="sidebar"]')!;
				const box = button.getBoundingClientRect();
				const rail = element.getBoundingClientRect();
				const others = Array.from(element.querySelectorAll('a, button')).filter(
					(other) => other !== button
				);
				return {
					lowest: others.every((other) => other.getBoundingClientRect().y < box.y),
					centred: Math.abs(box.x + box.width / 2 - rail.x - 32) < 2
				};
			})
		)
		.toEqual({ lowest: true, centred: true });
	await expect(aside.locator(':scope > :first-child button')).toHaveCount(0);
	await shot(page, 'sidebar-1280-collapsed');

	// The drawer ignores the rail choice and never offers the toggle.
	await page.setViewportSize({ width: 375, height: 800 });
	await expect(aside).toHaveCount(0);
	await page.getByRole('button', { name: 'Open navigation', exact: true }).click();
	const drawer = page.locator('dialog#navigation-drawer');
	await expect(drawer).toHaveAttribute('open', '');
	await expectNavLabelsFit(page, EN_LABELS);
	await expect(drawer.getByRole('link', { name: 'GitHub', exact: true })).toBeVisible();
	await expect(drawer.locator('[aria-controls="sidebar"]')).toHaveCount(0);
	await shot(page, 'sidebar-375-drawer');
});

test.describe('mobile', () => {
	test.use({ viewport: { width: 375, height: 812 } });

	test('the drawer opens from the header, closes on Escape and after navigating, and restores focus', async ({
		page
	}) => {
		await page.goto('/');
		await expect(page.locator('aside')).toHaveCount(0);
		const menu = page.getByRole('button', { name: 'Open navigation' });
		const drawer = page.locator('dialog#navigation-drawer');
		await expect(menu).toHaveAttribute('aria-expanded', 'false');
		await expect(drawer).not.toHaveAttribute('open', '');

		await menu.click();
		await expect(drawer).toHaveAttribute('open', '');
		await expect(menu).toHaveAttribute('aria-expanded', 'true');
		await expect(drawer.getByRole('link', { name: 'Web UI' })).toBeVisible();
		await expectNavLabelsFit(page, EN_LABELS);
		await page.keyboard.press('Escape');
		await expect(drawer).not.toHaveAttribute('open', '');
		await expect(menu).toBeFocused();

		await menu.click();
		await drawer.getByRole('link', { name: 'Web UI' }).click();
		await expect(page).toHaveURL(/#\/settings\/web-ui$/);
		await expect(heading(page)).toHaveText('Web UI');
		await expect(drawer).not.toHaveAttribute('open', '');
		await expect(menu).toBeFocused();

		await page.goto('/');
		await expect(page.getByRole('article')).toHaveCount(4);
		const overflow = await page.evaluate(() => {
			const main = document.getElementById('main')!;
			return { scrollWidth: main.scrollWidth, clientWidth: main.clientWidth };
		});
		expect(overflow.scrollWidth).toBeLessThanOrEqual(overflow.clientWidth);
	});

	test('tooltips inside the open drawer paint above it, hide on blur and Escape, and keep the focus flow', async ({
		page
	}) => {
		await page.goto('/');
		const menu = page.getByRole('button', { name: 'Open navigation' });
		const drawer = page.locator('dialog#navigation-drawer');
		const tip = page.locator('#tooltip');
		await menu.click();
		await expect(drawer).toHaveAttribute('open', '');
		expect(await drawer.evaluate((element) => element.matches(':modal'))).toBe(true);

		const github = drawer.getByRole('link', { name: 'GitHub' });
		// The drawer scrolls on this phone, and a scroll closes a tip: bring its foot into view, and
		// the scroll event past, before the focus.
		await drawer.locator('> div').evaluate(
			(panel) =>
				new Promise<void>((resolve) => {
					if (panel.scrollTop + panel.clientHeight >= panel.scrollHeight) return resolve();
					panel.addEventListener('scroll', () => resolve(), { once: true });
					panel.scrollTop = panel.scrollHeight;
				})
		);
		await github.focus();
		await expect(tip).toHaveText('GitHub');
		// The tip repeats the link's name, so it does not describe the link as well.
		await expect(github).not.toHaveAttribute('aria-describedby', /tooltip/);
		// In the top layer after the modal drawer, so it is painted over it rather than behind it.
		expect(await tip.evaluate((element) => element.matches(':popover-open'))).toBe(true);
		const box = (await tip.boundingBox())!;
		const panel = (await drawer.locator('> div').boundingBox())!;
		expect(box.x + box.width).toBeLessThanOrEqual(panel.x + panel.width);
		const clip = { x: box.x, y: box.y, width: box.width, height: box.height };
		const evidence = test.info().outputPath('mobile-drawer-tooltip.png');
		await page.screenshot({ path: evidence, animations: 'disabled' });
		test.info().attach('mobile-drawer-tooltip', { path: evidence, contentType: 'image/png' });
		const shown = await page.screenshot({ clip, animations: 'disabled' });
		await github.blur();
		await expect(tip).toHaveCount(0);
		const hidden = await page.screenshot({ clip, animations: 'disabled' });
		expect(shown.equals(hidden)).toBe(false);

		await drawer.getByRole('button', { name: 'Dark' }).hover();
		await expect(tip).toHaveText('Dark');
		expect(await tip.evaluate((element) => element.matches(':popover-open'))).toBe(true);
		await page.keyboard.press('Escape');
		await expect(drawer).not.toHaveAttribute('open', '');
		await expect(menu).toBeFocused();
		// The drawer's tooltip went with it. The pointer still rests where Dark was, over whatever the
		// page shows there now, so bring it to the focused button before reading its own tooltip.
		await expect(tip).not.toHaveText('Dark');
		await menu.hover();
		await expect(tip).toHaveText('Open navigation');
		expect(await tip.evaluate((element) => element.matches(':popover-open'))).toBe(true);
		await page.mouse.move(200, 400);
		await menu.blur();
		await expect(tip).toHaveCount(0);
	});
});

test('the preferences menu is drawn beside its button from its first frame, not in the corner first', async ({
	page
}) => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.addInitScript(() => localStorage.setItem('jumpway.sidebarCollapsed', 'true'));
	await page.goto('/');
	const preferences = page
		.locator('aside')
		.getByRole('button', { name: 'Preferences', exact: true });
	await expect(preferences).toBeVisible();
	// Where the menu is in each of its first three frames.
	await page.evaluate(() => {
		const menu = document.getElementById('preferences-menu')!;
		const frames: string[] = ((window as unknown as { frames: string[] }).frames = []);
		const watch = () => {
			if (menu.matches(':popover-open')) {
				const { left, top } = menu.getBoundingClientRect();
				frames.push(`${Math.round(left)},${Math.round(top)}`);
			}
			if (frames.length < 3) requestAnimationFrame(watch);
		};
		requestAnimationFrame(watch);
	});
	await preferences.click();
	await expect(page.locator('#preferences-menu')).toBeVisible();
	const frames = await page.evaluate(async () => {
		const seen = (window as unknown as { frames: string[] }).frames;
		while (seen.length < 3) await new Promise((resolve) => requestAnimationFrame(resolve));
		return seen;
	});
	const button = (await preferences.boundingBox())!;
	expect(new Set(frames).size).toBe(1);
	const [left] = frames[0].split(',').map(Number);
	expect(left).toBeGreaterThan(button.x + button.width);
});
