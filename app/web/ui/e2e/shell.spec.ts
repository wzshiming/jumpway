import type { Page } from '@playwright/test';
import { snapshotTotals } from './fixtures/api.ts';
import { expect, test } from './fixtures/test.ts';
import { heading, kpi, nav } from './helpers/shell.ts';

// The application shell: the layout around every page and the recovery banner. The overview,
// the sidebar and the preferences have specs of their own.

test('an unreachable backend shows the recovery banner until a retry succeeds', async ({
	page,
	api,
	failures
}) => {
	// The refused status request itself is the point of this test.
	failures.allow = (entry) =>
		entry.includes('/apis/configs/status') || entry.includes('ERR_CONNECTION_REFUSED');
	api.down.add('/apis/configs/status');
	await page.goto('/');
	const banner = page.getByRole('main').getByRole('alert');
	await expect(banner).toContainText('Cannot reach JumpWay.');
	await expect(banner).toContainText('Edit Config');
	const runtime = page.locator('aside [data-state]').first();
	await expect(runtime).toHaveAttribute('data-state', 'unknown');
	await expect(runtime).toHaveText('Status unknown');
	await expect(kpi(page, 'active')).toHaveText(String(snapshotTotals.active));

	api.down.delete('/apis/configs/status');
	await banner.getByRole('button', { name: 'Retry' }).click();
	await expect(banner).toHaveCount(0);
	await expect(runtime).toHaveAttribute('data-state', 'running');
	await expect(runtime).toHaveText('Running');
});

test.describe('application shell', () => {
	// The viewport is the shell: the document never scrolls, #main does.
	const shell = (page: Page) =>
		page.evaluate(() => {
			const main = document.getElementById('main')!;
			const root = document.documentElement;
			const rect = (element: Element | null) => {
				const box = element?.getBoundingClientRect();
				return box ? { top: box.top, bottom: box.bottom, height: box.height } : null;
			};
			return {
				innerHeight: window.innerHeight,
				pageScrollY: window.scrollY,
				documentScrollable: root.scrollHeight > root.clientHeight,
				main: {
					scrollTop: main.scrollTop,
					scrollHeight: main.scrollHeight,
					clientHeight: main.clientHeight,
					scrollWidth: main.scrollWidth,
					clientWidth: main.clientWidth
				},
				aside: rect(document.querySelector('aside')),
				header: rect(document.querySelector('header'))
			};
		});
	// Brand, runtime, nav and footer stack in order inside the sidebar without overlapping.
	const sidebarStack = (page: Page) =>
		page.locator('aside').evaluate((aside) => {
			const parts = [
				aside.querySelector('a[href="#/"]'),
				aside.querySelector('[data-state]'),
				aside.querySelector('nav'),
				aside.querySelector('[aria-label="Resources"]')
			];
			return parts.map((part) => {
				const box = part!.getBoundingClientRect();
				return { top: Math.round(box.top), bottom: Math.round(box.bottom) };
			});
		});
	const scrollMain = async (page: Page, x: number, y: number) => {
		await page.mouse.move(x, y);
		await page.mouse.wheel(0, 600);
		await expect.poll(async () => (await shell(page)).main.scrollTop).toBeGreaterThan(0);
	};

	test('desktop: the sidebar spans the viewport, main owns the scroll, and a resize keeps it that way', async ({
		page
	}) => {
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.goto('/#/rules/office');
		await expect(heading(page)).toHaveText('office');
		const save = page.getByRole('button', { name: 'Save & Apply' });
		await expect(save).toBeVisible();
		let state = await shell(page);
		expect(state.documentScrollable).toBe(false);
		expect(state.main.scrollHeight).toBeGreaterThan(state.main.clientHeight);
		expect(state.main.scrollWidth).toBeLessThanOrEqual(state.main.clientWidth);
		expect(state.aside).toMatchObject({ top: 0, bottom: 800 });
		// The page-level sticky action bar is pinned to the main scroller's bottom edge.
		const bar = (await save.boundingBox())!;
		expect(bar.y + bar.height).toBeLessThanOrEqual(800);
		expect(bar.y).toBeGreaterThan(600);

		await scrollMain(page, 800, 400);
		state = await shell(page);
		expect(state.pageScrollY).toBe(0);
		expect(state.aside).toMatchObject({ top: 0, bottom: 800 });
		await expect(nav(page).getByRole('link', { name: 'Rules' })).toBeInViewport();
		// The sidebar is taller than the viewport, and scrolls on its own to its last link.
		const resources = page.locator('aside').getByRole('link', { name: 'GitHub' });
		await resources.scrollIntoViewIfNeeded();
		await expect(resources).toBeInViewport();
		expect((await shell(page)).main.scrollTop).toBeGreaterThan(0);
		await expect(save).toBeInViewport();

		// A short viewport: the sidebar shrinks with it and scrolls internally instead of clipping.
		await page.setViewportSize({ width: 1024, height: 600 });
		state = await shell(page);
		expect(state.documentScrollable).toBe(false);
		expect(state.aside).toMatchObject({ top: 0, bottom: 600 });
		expect(state.main.clientHeight).toBe(600);
		const github = page.locator('aside').getByRole('link', { name: 'GitHub' });
		await github.scrollIntoViewIfNeeded();
		await expect(github).toBeInViewport();
		await expect(nav(page).getByRole('link', { name: 'Config File' })).toBeInViewport();
		const stack = await sidebarStack(page);
		for (let index = 1; index < stack.length; index++) {
			expect(stack[index].top, `sidebar part ${index}`).toBeGreaterThanOrEqual(
				stack[index - 1].bottom
			);
		}
		// Scrolled to its end the resources fit; scrolled back, the brand starts at the top.
		expect(stack.at(-1)!.bottom).toBeLessThanOrEqual(600);
		await page.locator('aside').evaluate((aside) => (aside.scrollTop = 0));
		expect((await sidebarStack(page))[0].top).toBeGreaterThanOrEqual(0);

		// Growing back: no stale height from the smaller viewport.
		await page.setViewportSize({ width: 1440, height: 900 });
		state = await shell(page);
		expect(state.aside).toMatchObject({ top: 0, bottom: 900 });
		expect(state.main.clientHeight).toBe(900);
		expect(state.documentScrollable).toBe(false);

		// Navigating to another page starts it at the top.
		await scrollMain(page, 900, 450);
		await nav(page).getByRole('link', { name: 'Traffic by Rule' }).click();
		await expect(heading(page)).toHaveText('Traffic by Rule');
		expect((await shell(page)).main.scrollTop).toBe(0);
	});

	for (const viewport of [
		{ width: 375, height: 812 },
		{ width: 390, height: 844 }
	]) {
		test(`mobile ${viewport.width}x${viewport.height}: the top bar stays put, main scrolls under it and the drawer fits the viewport`, async ({
			page
		}) => {
			await page.setViewportSize(viewport);
			await page.goto('/#/rules/office');
			await expect(heading(page)).toHaveText('office');
			let state = await shell(page);
			expect(state.documentScrollable).toBe(false);
			expect(state.header).toMatchObject({ top: 0, height: 48 });
			expect(state.main.clientHeight).toBe(viewport.height - 48);
			expect(state.main.scrollHeight).toBeGreaterThan(state.main.clientHeight);
			expect(state.main.scrollWidth).toBeLessThanOrEqual(state.main.clientWidth);

			await scrollMain(page, viewport.width / 2, viewport.height / 2);
			state = await shell(page);
			expect(state.pageScrollY).toBe(0);
			expect(state.header).toMatchObject({ top: 0, height: 48 });
			await expect(page.getByRole('button', { name: 'Save & Apply' })).toBeInViewport();

			await page.getByRole('button', { name: 'Open navigation' }).click();
			const drawer = page.locator('dialog#navigation-drawer');
			await expect(drawer).toHaveAttribute('open', '');
			const panel = (await drawer.locator('> div').boundingBox())!;
			expect(panel.y).toBe(0);
			expect(panel.height).toBeLessThanOrEqual(viewport.height);
			// Its links scroll within it, to the last.
			const resources = drawer.getByRole('link', { name: 'GitHub' });
			await resources.scrollIntoViewIfNeeded();
			await expect(resources).toBeInViewport();
		});
	}
});

test.describe('screenshots', { tag: '@screenshots' }, () => {
	// Viewport shots: the shell is the viewport, so a "full page" is what the user sees.
	const shoot = async (page: Page, name: string) => {
		const path = test.info().outputPath(name + '.png');
		await page.screenshot({ path, animations: 'disabled' });
		test.info().attach(name, { path, contentType: 'image/png' });
	};

	test('desktop en light and zh dark', async ({ page }) => {
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.goto('/');
		await expect(page.getByRole('article')).toHaveCount(4);
		await shoot(page, 'desktop-en-light');
		await page.getByRole('button', { name: 'Dark' }).click();
		await page.goto('/?lang=zh#/');
		await expect(heading(page)).toHaveText('规则');
		await shoot(page, 'desktop-zh-dark');
	});

	test('desktop long page scrolled and a short viewport', async ({ page }) => {
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.goto('/#/rules/office');
		await expect(heading(page)).toHaveText('office');
		await page.mouse.move(800, 400);
		await page.mouse.wheel(0, 600);
		await expect
			.poll(() => page.evaluate(() => document.getElementById('main')!.scrollTop))
			.toBeGreaterThan(0);
		await shoot(page, 'desktop-editor-scrolled');
		await page.setViewportSize({ width: 1024, height: 600 });
		await page.goto('/');
		await expect(page.getByRole('article')).toHaveCount(4);
		await shoot(page, 'short-1024x600-overview');
	});

	test('mobile en light and zh dark drawer', async ({ page }) => {
		await page.setViewportSize({ width: 375, height: 812 });
		await page.goto('/');
		await expect(page.getByRole('article')).toHaveCount(4);
		await shoot(page, 'mobile-en-light');
		await page.setViewportSize({ width: 390, height: 844 });
		await page.goto('/?lang=zh#/');
		await expect(page.getByRole('article')).toHaveCount(4);
		await page.getByRole('button', { name: '打开导航' }).click();
		await page.getByRole('button', { name: '深色' }).click();
		await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
		await shoot(page, 'mobile-zh-dark-drawer');
	});
});
