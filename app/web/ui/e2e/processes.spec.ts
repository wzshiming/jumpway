import type { Page } from '@playwright/test';
import { expect, test } from './fixtures/test.ts';
import { count } from './mockApi.ts';

// The process network page in real Chrome against the mocked report: layout at every width and
// in both languages, filters, expansion, route help and polling.

const items = (page: Page) => page.locator('article[data-process]');
const names = (page: Page) => items(page).locator('[data-process-name]');
const shots = process.env.JW_SHOTS ? (process.env.JW_SHOTS_DIR ?? '/tmp/jw-processes-shots/') : '';

async function shoot(page: Page, name: string) {
	if (shots)
		await page.screenshot({ path: shots + name + '.png', animations: 'disabled', fullPage: true });
}

// Nothing reaches past the viewport, and every socket row keeps its addresses inside its item.
async function expectFits(page: Page, name: string) {
	const problems = await page.evaluate(() => {
		const out: string[] = [];
		const main = document.getElementById('main')!;
		if (main.scrollWidth > main.clientWidth)
			out.push(`main ${main.scrollWidth}/${main.clientWidth}`);
		for (const article of document.querySelectorAll<HTMLElement>('article[data-process]')) {
			const box = article.getBoundingClientRect();
			for (const element of article.querySelectorAll<HTMLElement>(
				'[data-socket] > *, [data-route-count], [data-process-name], [data-exe]'
			)) {
				const inner = element.getBoundingClientRect();
				if (inner.right > box.right + 1 || inner.left < box.left - 1)
					out.push(`${article.dataset.process} ${element.textContent?.trim()} outside its item`);
				if (
					element.scrollWidth > element.clientWidth + 1 &&
					getComputedStyle(element).overflow !== 'visible'
				)
					out.push(`${article.dataset.process} ${element.textContent?.trim()} clipped`);
			}
		}
		// The binary's name keeps one line.
		for (const exe of document.querySelectorAll<HTMLElement>('[data-exe]')) {
			const lineHeight = parseFloat(getComputedStyle(exe).lineHeight);
			if (exe.getBoundingClientRect().height > lineHeight * 1.5)
				out.push(`${exe.textContent} wraps`);
		}
		return out;
	});
	expect(problems, name).toEqual([]);
}

for (const [viewport, label] of [
	[{ width: 1280, height: 800 }, 'desktop'],
	[{ width: 375, height: 812 }, 'mobile']
] as const) {
	test(`${label}: processes and their sockets fit in en light and zh dark`, async ({ page }) => {
		await page.setViewportSize(viewport);
		for (const [lang, theme, heading, expand] of [
			['en', 'light', 'Processes', 'Expand: '],
			['zh', 'dark', '本机进程', '展开: ']
		] as const) {
			await page.goto(`/?lang=${lang}#/processes`);
			await page.evaluate((value) => localStorage.setItem('jumpway.theme', value), theme);
			await page.reload();
			await expect(page.getByRole('heading', { level: 1 })).toHaveText(heading);
			await expect(names(page)).toHaveText(['jumpway', 'curl', 'electron-app', 'nginx']);
			await expectFits(page, `${label}-${lang}`);
			await shoot(page, `${label}-processes-${lang}-${theme}`);
			for (const name of ['jumpway (4000)', 'curl (4242)', 'electron-app (5100)', 'nginx (300)'])
				await page.getByRole('button', { name: expand + name }).click();
			await expect(page.locator('[data-socket]')).toHaveCount(10);
			await expectFits(page, `${label}-${lang}-expanded`);
			await shoot(page, `${label}-processes-expanded-${lang}-${theme}`);
		}
	});
}

test('filters, search and the proxied socket link to its rule’s connections', async ({ page }) => {
	await page.goto('/#/processes');
	await expect(items(page)).toHaveCount(4);
	await expect(page.locator('[data-process-count]')).toHaveText('4 processes');
	await expect(page.getByRole('status')).toContainText(
		'3 sockets belong to processes JumpWay cannot inspect.'
	);

	await page.getByRole('combobox', { name: 'Route' }).selectOption({ label: 'Bypassing JumpWay' });
	await expect(names(page)).toHaveText(['electron-app']);
	await expect(page.locator('[data-process-count]')).toHaveText('1 of 4 processes');
	await page.getByRole('combobox', { name: 'Route' }).selectOption({ label: 'All processes' });

	// The header names the binary only; expanding shows where it lives.
	const app = page.locator('article[data-process="5100"]');
	await expect(app.locator('[data-exe]')).toHaveText('Electron App Helper (Renderer)');
	await app.getByRole('button', { name: 'Expand: electron-app (5100)' }).click();
	await expect(app.locator('[data-exe-full]')).toHaveText(
		'/Applications/Electron App.app/Contents/Frameworks/Electron App Helper (Renderer).app/Contents/MacOS/Electron App Helper (Renderer)'
	);
	await app.getByRole('button', { name: 'Collapse: electron-app (5100)' }).click();

	await page.getByRole('searchbox', { name: 'Search' }).fill('example.com');
	await expect(names(page)).toHaveText(['curl']);
	await page.getByRole('button', { name: 'Expand: curl (4242)' }).click();
	const route = page
		.locator(
			'[data-socket="proxied"] [data-route-count], [data-socket="proxied"] span[class*="rounded-md"]'
		)
		.first();
	await route.hover();
	await expect(page.locator('#tooltip')).toContainText('a rule is carrying right now');
	// The socket's rule is the usual rule chip: its card leads on to the rule's connections.
	await page.locator('[data-socket-rule] [data-rule-ref="office"]').hover();
	const card = page.locator('#inspect[data-inspect="rule"]');
	await expect(card).toBeVisible();
	await card.getByRole('link', { name: 'Connections' }).click();
	await expect(page).toHaveURL(/#\/connections\?rule=office$/);
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Connections');
});

test('the page polls every two seconds only while it is shown', async ({ page, api }) => {
	await page.clock.install();
	await page.goto('/#/processes');
	await expect(items(page)).toHaveCount(4);
	const first = count(api, 'GET /apis/processes');
	await page.clock.runFor(2_000);
	await expect.poll(() => count(api, 'GET /apis/processes')).toBe(first + 1);
	await page.goto('/#/');
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Rules');
	const left = count(api, 'GET /apis/processes');
	await page.clock.runFor(10_000);
	expect(count(api, 'GET /apis/processes')).toBe(left);
});

test('public peers carry their country, with the autonomous system in a tooltip', async ({
	page,
	api
}) => {
	api.geo = {
		'203.0.113.9': { status: 'found', country: 'JP', asn: 64500, org: 'Example Net' },
		'2001:db8::99': { status: 'found', asn: 64501 }
	};
	await page.setViewportSize({ width: 375, height: 812 });
	await page.goto('/#/processes');
	await page.getByRole('button', { name: 'Expand: jumpway (4000)' }).click();
	const tag = page.locator('[data-geo="JP"]');
	await expect(tag).toHaveText('\u{1F1EF}\u{1F1F5} JP');
	await expect(tag).toHaveAccessibleName('Japan · AS64500 Example Net');
	await tag.hover();
	await expect(page.locator('#inspect [data-inspect-country]')).toHaveText('🇯🇵 Japan (JP)');
	await expect(page.locator('#inspect [data-inspect-as]')).toHaveText('AS64500 Example Net');
	await page.mouse.move(0, 0);
	await page.getByRole('button', { name: 'Expand: electron-app (5100)' }).click();
	await expect(page.locator('[data-geo=""]')).toHaveText('AS64501');
	await expectFits(page, 'geo');
	// Loopback and private peers are not tagged, and an address is asked for once per page load.
	await expect(page.locator('[data-geo]')).toHaveCount(2);
	const asked = count(api, 'POST /apis/geo');
	await page.getByRole('button', { name: 'Collapse: jumpway (4000)' }).click();
	await page.getByRole('button', { name: 'Expand: jumpway (4000)' }).click();
	await expect(tag).toBeVisible();
	expect(count(api, 'POST /apis/geo')).toBe(asked);
});
