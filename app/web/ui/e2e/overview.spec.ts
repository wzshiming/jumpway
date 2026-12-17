import type { Locator, Page } from '@playwright/test';
import type { Rule } from '../src/lib/types.ts';
import { SECRET, rulesFixture, snapshotTotals } from './fixtures/api.ts';
import { expect, test } from './fixtures/test.ts';
import { heading, kpi, nav } from './helpers/shell.ts';
import { count } from './mockApi.ts';

// The overview: the KPI strip, the rule cards, their rate traces and enable switches, and the
// stats polling that feeds them.

const compact = async (locator: Locator) => (await locator.innerText()).replace(/\s+/g, ' ').trim();

test('the overview shows KPIs and one card per rule from the API', async ({ page, api }) => {
	await page.goto('/');
	await expect(heading(page)).toHaveText('Rules');
	await expect(page).toHaveTitle('Rules · JumpWay');
	await expect(kpi(page, 'rules')).toHaveText('2 Running');
	await expect(kpi(page, 'rule-states')).toHaveText('4 configured · 1 Retrying · 1 Disabled');
	await expect(kpi(page, 'active')).toHaveText(String(snapshotTotals.active));
	// The direction arrows carry their names for assistive technology.
	expect(await compact(kpi(page, 'rate'))).toBe(
		`Upload ${snapshotTotals.rateUp} Download ${snapshotTotals.rateDown}`
	);
	expect(await compact(kpi(page, 'total'))).toBe(
		`Upload ${snapshotTotals.up} Download ${snapshotTotals.down}`
	);

	const cards = page.getByRole('article');
	await expect(cards).toHaveCount(4);
	await expect(cards.locator('[data-state]')).toHaveText([
		'Running',
		'Running',
		'Retrying (3)',
		'Disabled'
	]);
	const office = cards.nth(0);
	await expect(office).toContainText('office');
	await expect(office).toContainText('127.0.0.1:18097');
	await expect(office).toContainText('Exit chain · 2 hops');
	await expect(office).toContainText('12.0 KB/s');
	await expect(office.getByRole('link', { name: 'Edit' })).toHaveAttribute(
		'href',
		'#/rules/office'
	);
	await expect(office.getByRole('link', { name: 'Traffic by Rule' })).toHaveAttribute(
		'href',
		'#/stats?rule=office'
	);
	await expect(cards.nth(1)).toContainText('10.0.0.5:5432');
	await expect(cards.nth(2)).toContainText('connection refused');
	await expect(cards.nth(2)).toContainText('listen through "ssh://xxxxx@edge.example:22"');

	await expect(page.getByText('Running', { exact: true }).first()).toBeVisible();
	await expect(page.getByText('127.0.0.1:1088')).toBeVisible();
	// The backend echoes proxy URLs verbatim in errors; the UI masks their userinfo everywhere.
	await expect(page.locator('aside')).toContainText(
		'invalid proxy URL "socks5://xxxxx@host:bad": parse "socks5://xxxxx@host:bad": invalid port ":bad" after host (e.g. socks5://host:1080)'
	);
	const html = await page.content();
	expect(html).not.toContain(SECRET);
	expect(html).not.toContain('review-user');
	expect(api.requests).toContain('GET /apis/configs/rules');
	expect(api.requests).toContain('GET /apis/configs/status');
});

test('the KPI strip folds to two columns beside the expanded sidebar and never splits a state segment', async ({
	page,
	api
}) => {
	// 768px wide: the sidebar is expanded and the content beside it is about 480px.
	await page.setViewportSize({ width: 768, height: 900 });
	// A slow status: meanwhile every enabled rule counts as "Status unknown", the longest segment.
	let release!: () => void;
	api.delay.set(
		'GET /apis/configs/status',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await page.goto('/');
	await expect(page.getByRole('article')).toHaveCount(4);
	const states = kpi(page, 'rule-states');
	await expect(states).toHaveText('4 configured · 3 Status unknown · 1 Disabled');
	// A segment is its count, its name and the separator after it: one line of text-xs each, so
	// the line only ever breaks between segments and a separator never starts a line. The columns
	// here are wide enough for every segment, so the nowrap itself is asserted too.
	const expectSegmentsOnOneLineEach = async (texts: string[]) => {
		const segments = await states.locator('> span').evaluateAll((spans) =>
			spans.map((span) => ({
				text: span.textContent!.replace(/\s+/g, ' ').trim(),
				height: span.getBoundingClientRect().height,
				whiteSpace: getComputedStyle(span).whiteSpace
			}))
		);
		for (const segment of segments) {
			expect(segment.height, segment.text).toBeLessThan(20);
			expect(segment.whiteSpace, segment.text).toBe('nowrap');
		}
		expect(segments.map((segment) => segment.text)).toEqual(texts);
	};
	const overflow = () =>
		page.evaluate(() => {
			const main = document.getElementById('main')!;
			return main.scrollWidth - main.clientWidth;
		});
	const box = async (name: string) => (await kpi(page, name).boundingBox())!;
	await expectSegmentsOnOneLineEach(['4 configured ·', '3 Status unknown ·', '1 Disabled']);
	expect(await overflow()).toBeLessThanOrEqual(0);
	// Two columns: the rate tile sits below the rules tile.
	await expect
		.poll(async () => {
			const rules = await box('rules');
			return (await box('rate')).y - (rules.y + rules.height);
		})
		.toBeGreaterThan(0);

	// On a desktop the four tiles share one row.
	await page.setViewportSize({ width: 1280, height: 800 });
	await expect
		.poll(async () => Math.abs((await box('total')).y - (await box('rules')).y))
		.toBeLessThanOrEqual(2);
	release();
	await expect(kpi(page, 'rules')).toHaveText('2 Running');
	await expect(states).toHaveText('4 configured · 1 Retrying · 1 Disabled');
	await expectSegmentsOnOneLineEach(['4 configured ·', '1 Retrying ·', '1 Disabled']);
	expect(await overflow()).toBeLessThanOrEqual(0);
});

test('while the rule list is pending the overview grid holds three card skeletons, and the cards replace them in place', async ({
	page,
	api
}) => {
	await page.setViewportSize({ width: 1280, height: 800 });
	const hold = () => {
		let release!: () => void;
		api.delay.set(
			'GET /apis/configs/rules',
			new Promise<void>((resolve) => {
				release = resolve;
			})
		);
		return release;
	};
	const release = hold();
	await page.goto('/');
	const section = page.locator('section[aria-label="Rules"]');
	const grid = section.locator('> div').first();
	const skeletonCards = grid.locator('[data-skeleton-card]');
	await expect(section).toHaveAttribute('aria-busy', 'true');
	await expect(skeletonCards).toHaveCount(3);
	await expect(skeletonCards.locator('[data-skeleton]').first()).toBeVisible();
	await expect(section.locator('.sr-only', { hasText: 'Loading...' })).toHaveCount(1);
	await expect(page.getByRole('article')).toHaveCount(0);
	// Tops are relative to the grid: the KPI line above it gains its state dots when the rules land.
	const boxes = (locator: Locator) =>
		locator.evaluateAll((elements) =>
			elements.map((element) => {
				const box = element.getBoundingClientRect();
				const grid = element.parentElement!.getBoundingClientRect();
				return { top: Math.round(box.top - grid.top), height: Math.round(box.height) };
			})
		);
	const overflow = () =>
		page.evaluate(() => {
			const main = document.getElementById('main')!;
			return main.scrollWidth - main.clientWidth;
		});
	// Three columns at 1280: the placeholders share one row and stand about as tall as a card.
	const placeholders = await boxes(skeletonCards);
	expect(new Set(placeholders.map((box) => box.top)).size).toBe(1);
	for (const box of placeholders) expect(box.height).toBeGreaterThan(160);
	expect(await overflow()).toBeLessThanOrEqual(0);
	const gridBefore = (await grid.boundingBox())!;
	if (process.env.JW_SHOTS)
		await page.screenshot({
			path: '/tmp/jw-polish-s5-shots/overview-skeleton-1280.png',
			animations: 'disabled'
		});
	release();
	await expect(page.getByRole('article')).toHaveCount(4);
	await expect(skeletonCards).toHaveCount(0);
	await expect(page.locator('[data-skeleton]')).toHaveCount(0);
	await expect(section).not.toHaveAttribute('aria-busy', 'true');
	await expect(section.locator('.sr-only', { hasText: 'Loading...' })).toHaveCount(0);
	// The same grid, as wide and in the same column; the first row of cards starts where the
	// placeholders did.
	const gridAfter = (await grid.boundingBox())!;
	expect([gridAfter.x, gridAfter.width]).toEqual([gridBefore.x, gridBefore.width]);
	expect(Math.abs(gridAfter.y - gridBefore.y)).toBeLessThan(2);
	const cards = await boxes(page.getByRole('article'));
	expect(cards.slice(0, 3).map((box) => box.top)).toEqual(placeholders.map((box) => box.top));
	expect(await overflow()).toBeLessThanOrEqual(0);
	// One column on a phone, where the card footer wraps its icons under the rates: the
	// placeholders must wrap the same way, or every card below the first lands lower than its
	// placeholder stood.
	await page.setViewportSize({ width: 375, height: 900 });
	const releasePhone = hold();
	await page.goto('/');
	await expect(skeletonCards).toHaveCount(3);
	const phonePlaceholders = await boxes(skeletonCards);
	expect(new Set(phonePlaceholders.map((box) => box.top)).size).toBe(3);
	expect(await overflow()).toBeLessThanOrEqual(0);
	releasePhone();
	await expect(page.getByRole('article')).toHaveCount(4);
	// The first two fixture rules carry no runtime error, so their cards are exactly a placeholder tall.
	const phoneCards = await boxes(page.getByRole('article'));
	expect(phoneCards.slice(0, 3).map((box) => box.top)).toEqual(
		phonePlaceholders.map((box) => box.top)
	);
	expect(phoneCards.slice(0, 2).map((box) => box.height)).toEqual(
		phonePlaceholders.slice(0, 2).map((box) => box.height)
	);
	expect(await overflow()).toBeLessThanOrEqual(0);
	if (process.env.JW_SHOTS) {
		await page.addInitScript(() => localStorage.setItem('jumpway.theme', 'dark'));
		const releaseDark = hold();
		await page.goto('/');
		await expect(skeletonCards).toHaveCount(3);
		await page.screenshot({
			path: '/tmp/jw-polish-s5-shots/overview-skeleton-1280-dark.png',
			animations: 'disabled'
		});
		releaseDark();
		await expect(page.getByRole('article')).toHaveCount(4);
	}
});

test('the rate KPI and every card trace the recent rates: the lines fill in with the polls in the arrow colours of both themes, hold a fixed slot beside the stacked numbers and hide where the tile is too narrow', async ({
	page,
	api
}) => {
	const shots = process.env.JW_SHOTS ? '/tmp/jw-polish-s4b-shots/' : '';
	const shoot = async (name: string, target: Page | Locator = page) => {
		if (shots) await target.screenshot({ path: shots + name + '.png', animations: 'disabled' });
	};
	const kpiLine = page.locator('[data-kpi="rate"] ~ svg[data-sparkline]');
	const cards = page.getByRole('article');
	const cardLine = cards.nth(0).locator('footer svg[data-sparkline]');
	// A card footer: the rates group (two stacked values, then the line) and the icon actions.
	const cardRates = cards.nth(0).locator('footer > span').first();
	const cardValues = cardRates.locator('> span').first();
	const cardActions = cards.nth(0).locator('footer > span').last();
	const office = api.snapshot.rules![0].stats;
	// Rates that move each second, so the lines have a shape worth looking at.
	const wobble = async (steps: number) => {
		for (let step = 1; step <= steps; step++) {
			office.rate_up = 12_288 * (1 + (step % 3));
			office.rate_down = 1_048_576 / (1 + (step % 4));
			await page.waitForResponse((response) => response.url().endsWith('/apis/stats/summary'));
		}
	};
	// Rates whose strings are 8, 9 and 11 characters long: the text slot must not resize.
	const WIDTHS = [
		[1_048_576, '1.0 MB/s'],
		[12_288, '12.0 KB/s'],
		[1_048_473, '1023.9 KB/s']
	] as const;
	const rate = async (value: number, text: string) => {
		office.rate_up = value;
		office.rate_down = value;
		await page.waitForResponse((response) => response.url().endsWith('/apis/stats/summary'));
		await expect.poll(() => compact(cardRates)).toBe(`Upload ${text} Download ${text}`);
	};
	const at = async (locator: Locator) => {
		const box = (await locator.boundingBox())!;
		return [box.x, box.y];
	};
	const overlaps = (a: { y: number; height: number }, b: { y: number; height: number }) =>
		a.y < b.y + b.height && a.y + a.height > b.y;
	const points = (locator: Locator) =>
		locator.locator('polyline').evaluateAll((lines) =>
			lines.map((line) =>
				line
					.getAttribute('points')!
					.split(' ')
					.map((p) => p.split(',').map(Number))
			)
		);
	const overflow = () =>
		page.evaluate(() => {
			const main = document.getElementById('main')!;
			return main.scrollWidth - main.clientWidth;
		});
	// The lines' resolved stroke colours and the opaque background behind the first one.
	const colours = (locator: Locator) =>
		locator.locator('polyline').evaluateAll((lines) => {
			const opaque = (element: Element | null): string => {
				for (let node = element; node; node = node.parentElement) {
					const background = getComputedStyle(node).backgroundColor;
					if (background && background !== 'rgba(0, 0, 0, 0)' && background !== 'transparent')
						return background;
				}
				return getComputedStyle(document.body).backgroundColor;
			};
			return {
				strokes: lines.map((line) => {
					const style = getComputedStyle(line);
					return style.stroke === 'currentcolor' ? style.color : style.stroke;
				}),
				background: opaque(lines[0]?.closest('svg') ?? null)
			};
		});

	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/');
	await expect(cards).toHaveCount(4);
	await expect(kpiLine).toHaveCount(1);
	await expect(cards.locator('footer svg[data-sparkline]')).toHaveCount(4);
	await expect(page.locator('[data-kpi="total"] ~ svg[data-sparkline]')).toHaveCount(0);
	await wobble(4);
	await expect.poll(async () => (await points(kpiLine)).length).toBe(2);
	await expect.poll(async () => (await points(cardLine)).length).toBe(2);
	for (const locator of [kpiLine, cardLine]) {
		const lines = await points(locator);
		for (const line of lines) {
			expect(line.length).toBeGreaterThanOrEqual(3);
			expect(line.at(-1)![0]).toBe(119);
		}
		await expect(locator).toHaveAttribute('aria-hidden', 'true');
	}
	// 64×40 beside the KPI's two values, 64×36 beside a card's: to the right of the numbers and
	// level with them, never on a line of their own; a card's line stays clear of its actions.
	const kpiBox = (await kpiLine.boundingBox())!;
	const kpiValues = (await kpi(page, 'rate').boundingBox())!;
	expect([Math.round(kpiBox.width), Math.round(kpiBox.height)]).toEqual([64, 40]);
	expect(kpiBox.x).toBeGreaterThanOrEqual(kpiValues.x + kpiValues.width);
	expect(overlaps(kpiBox, kpiValues)).toBe(true);
	const cardBox = (await cardLine.boundingBox())!;
	const valuesBox = (await cardValues.boundingBox())!;
	const actionsBox = (await cardActions.boundingBox())!;
	// The 32px actions overhang the row they sit on by their negative margins.
	const actionsRow = await cardActions.evaluate(
		(element) =>
			element.getBoundingClientRect().top - parseFloat(getComputedStyle(element).marginTop)
	);
	const card = (await cards.nth(0).boundingBox())!;
	expect([Math.round(cardBox.width), Math.round(cardBox.height)]).toEqual([64, 36]);
	expect(cardBox.x).toBeGreaterThanOrEqual(valuesBox.x + valuesBox.width);
	expect(overlaps(cardBox, valuesBox)).toBe(true);
	expect(cardBox.x + cardBox.width).toBeLessThanOrEqual(card.x + card.width);
	expect(
		cardBox.x + cardBox.width <= actionsBox.x || cardBox.y + cardBox.height <= actionsRow
	).toBe(true);
	// The numbers read as before; the line adds no text.
	expect(await compact(kpi(page, 'rate'))).toMatch(/^Upload \S+ \S+ Download \S+ \S+$/);
	expect(await overflow()).toBeLessThanOrEqual(0);
	// Whatever the numbers' length, nothing after them moves: the lines and the actions keep their
	// places through 8-, 9- and 11-character rates, to within Chrome's 1/64px layout unit.
	const places = async () => ({
		kpi: await at(kpiLine),
		card: await at(cardLine),
		actions: await at(cardActions)
	});
	const held = await places();
	for (const [value, text] of WIDTHS) {
		await rate(value, text);
		const now = await places();
		for (const key of ['kpi', 'card', 'actions'] as const)
			for (const axis of [0, 1])
				expect(Math.abs(now[key][axis] - held[key][axis]), `${text} ${key}`).toBeLessThan(0.1);
	}
	expect(await overflow()).toBeLessThanOrEqual(0);
	const light = await colours(kpiLine);
	expect(new Set([...light.strokes, light.background]).size).toBe(3);
	await shoot('overview-1280-trend');
	await shoot('kpi-rate', kpi(page, 'rate').locator('..'));
	await shoot('card-footer', cards.nth(0).locator('footer'));

	// Dark theme: still two distinct colours, neither the background's.
	await page.addInitScript(() => localStorage.setItem('jumpway.theme', 'dark'));
	await page.goto('/');
	await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
	await expect(cards).toHaveCount(4);
	await wobble(3);
	await expect.poll(async () => (await points(kpiLine)).length).toBe(2);
	const dark = await colours(kpiLine);
	expect(new Set([...dark.strokes, dark.background]).size).toBe(3);
	expect(dark.background).not.toBe(light.background);
	expect(await overflow()).toBeLessThanOrEqual(0);
	await shoot('overview-1280-trend-dark');

	// A phone: the footer wraps its actions under the rates; nothing leaves the card. The KPI tile
	// is too narrow for a line beside its values and shows none.
	await page.addInitScript(() => localStorage.removeItem('jumpway.theme'));
	await page.setViewportSize({ width: 375, height: 812 });
	await page.goto('/');
	await expect(cards).toHaveCount(4);
	await wobble(3);
	await expect.poll(async () => (await points(cardLine)).length).toBe(2);
	await expect(kpiLine).toBeHidden();
	await expect(cardLine).toBeVisible();
	expect(await overflow()).toBeLessThanOrEqual(0);
	const inside = await cards.evaluateAll((articles) =>
		articles.every((article) => {
			const box = article.getBoundingClientRect();
			return Array.from(
				article.querySelectorAll('svg[data-sparkline], footer a, footer button')
			).every((element) => {
				const rect = element.getBoundingClientRect();
				return rect.left >= box.left - 1 && rect.right <= box.right + 1;
			});
		})
	);
	expect(inside).toBe(true);
	await shoot('overview-375-trend');

	// 1024 beside the expanded sidebar: four KPI tiles of about 170px, too narrow for the line,
	// which hides rather than wrapping under the values; the cards keep theirs.
	await page.setViewportSize({ width: 1024, height: 800 });
	await page.goto('/');
	await expect(cards).toHaveCount(4);
	expect((await page.locator('aside').boundingBox())!.width).toBeGreaterThan(200);
	const tile = async (name: string) => (await kpi(page, name).boundingBox())!;
	expect(Math.abs((await tile('total')).y - (await tile('rules')).y)).toBeLessThanOrEqual(2);
	await expect(kpiLine).toBeHidden();
	await expect(kpiLine).toHaveCount(1);
	for (let index = 0; index < 4; index++)
		await expect(cards.nth(index).locator('footer svg[data-sparkline]')).toBeVisible();
	expect(await overflow()).toBeLessThanOrEqual(0);
	await shoot('overview-1024-expanded');
});

test('stats poll every second on the overview and pause on a placeholder page', async ({
	page,
	api
}) => {
	await page.goto('/');
	// The overview shows the rules' totals alone: it never reads their targets and connections.
	await expect.poll(() => count(api, 'GET /apis/stats/summary')).toBeGreaterThanOrEqual(3);
	expect(count(api, 'GET /apis/stats')).toBe(0);
	await nav(page).getByRole('link', { name: 'Web UI' }).click();
	await expect(heading(page)).toHaveText('Web UI');
	const paused = count(api, 'GET /apis/stats/summary');
	await page.waitForTimeout(2_500);
	expect(count(api, 'GET /apis/stats/summary')).toBeLessThanOrEqual(paused + 1);
	await nav(page).getByRole('link', { name: 'Rules' }).click();
	await expect.poll(() => count(api, 'GET /apis/stats/summary')).toBeGreaterThan(paused + 1);
	expect(count(api, 'GET /apis/stats')).toBe(0);
});

test('a card switch re-reads the rule, writes it back with only `disabled` changed and reports honestly', async ({
	page,
	api,
	failures
}) => {
	failures.allow = (entry) => entry.startsWith('http 400') || entry.includes('status of 400');
	await page.goto('/');
	const cards = page.getByRole('article');
	await expect(cards).toHaveCount(4);
	const office = cards.nth(0);
	const toggle = office.getByRole('switch', { name: 'Enabled' });
	await expect(toggle).toBeChecked();
	await expect(cards.nth(3).getByRole('switch', { name: 'Enabled' })).not.toBeChecked();

	// The overview's copy is stale: the exit chain grew behind its back; the write must carry it.
	const latestWay = [...(api.rules[0].forward.way as unknown[]), 'ssh://ops@third.example:22'];
	api.rules[0].forward.way = latestWay as Rule['forward']['way'];
	const statusReads = count(api, 'GET /apis/configs/status');
	let release!: () => void;
	api.delay.set(
		'PUT /apis/configs/rules/office',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await toggle.click();
	await expect(toggle).toBeDisabled();
	await expect(toggle).toBeChecked();
	await expect(office.locator('[data-state]')).toHaveText('Running');
	// A second toggle while pending (Space on the still-focused control) must not write again.
	await page.keyboard.press('Space');
	release();
	await expect(toggle).not.toBeChecked();
	await expect(toggle).toBeEnabled();
	// Keyboard users keep their place: the answered switch takes focus back.
	await expect(toggle).toBeFocused();
	await expect(office.locator('[data-state]')).toHaveText('Disabled');
	expect(api.requests.filter((entry) => entry.endsWith('/rules/office'))).toEqual([
		'GET /apis/configs/rules/office',
		'PUT /apis/configs/rules/office'
	]);
	expect(api.writes).toEqual([
		{
			method: 'PUT',
			path: '/apis/configs/rules/office',
			body: { ...rulesFixture[0], forward: { way: latestWay }, disabled: true }
		}
	]);
	await expect(page.getByRole('status').filter({ hasText: 'Saved and applied.' })).toBeVisible();
	await expect.poll(() => count(api, 'GET /apis/configs/status')).toBeGreaterThan(statusReads);
	// The card now draws the stored rule: the hop added behind its back is dialed first.
	await expect(office.locator('[data-route-segment="forward"] [data-route-hop]')).toHaveText([
		'third.example ssh',
		'bastion.example ssh +1',
		'hop-a.example socks5'
	]);

	// Enabling drops `disabled` and keeps the credentials exactly as stored.
	const lab = cards.nth(3);
	await lab.getByRole('switch', { name: 'Enabled' }).click();
	await expect(lab.getByRole('switch', { name: 'Enabled' })).toBeChecked();
	const { disabled: _, ...labEnabled } = rulesFixture[3];
	expect(api.writes[1].body).toEqual(labEnabled);
	expect(await page.content()).not.toContain('placeholder');

	// A rejected write leaves the switch where it was and says why.
	const mirror = cards.nth(1).getByRole('switch', { name: 'Enabled' });
	api.fail.set('PUT /apis/configs/rules/mirror', 'rules[1].listen.port 18098 is in use');
	await mirror.click();
	await expect(page.getByRole('alert').filter({ hasText: '18098 is in use' })).toBeVisible();
	await expect(mirror).toBeChecked();
	await expect(mirror).toBeEnabled();
	expect(api.rules[1].disabled).toBeUndefined();

	// Written to disk but not applied: the stored value shows, with a warning instead of a success.
	const tunnel = cards.nth(2).getByRole('switch', { name: 'Enabled' });
	api.fail.set('PUT /apis/configs/rules/db-tunnel', 'saved, but reload failed: store is locked');
	await tunnel.click();
	await expect(page.getByRole('alert').filter({ hasText: 'store is locked' })).toBeVisible();
	await expect(tunnel).not.toBeChecked();
	expect(api.rules[2].disabled).toBe(true);
	expect(api.writes).toHaveLength(4);
});

test('a switch whose re-read is still pending when the page is left never writes what it read', async ({
	page,
	api,
	failures
}) => {
	// Leaving the overview abandons the read; Chrome reports the aborted fetch as a failed request.
	failures.allow = (entry) =>
		entry.startsWith('requestfailed: ') && entry.endsWith('/apis/configs/rules/office');
	await page.goto('/');
	const cards = page.getByRole('article');
	await expect(cards).toHaveCount(4);
	const office = cards.nth(0);
	const toggle = office.getByRole('switch', { name: 'Enabled' });
	let release!: () => void;
	api.delay.set(
		'GET /apis/configs/rules/office',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await toggle.click();
	await expect(toggle).toBeDisabled();
	await expect.poll(() => count(api, 'GET /apis/configs/rules/office')).toBe(1);
	expect(api.writes).toEqual([]);

	// Meanwhile the rule is edited and saved in the editor.
	await office.getByRole('link', { name: 'Edit' }).click();
	await expect(heading(page)).toHaveText('office');
	const port = page.getByLabel('Port', { exact: true });
	await expect(port).toHaveValue('18097');
	await port.fill('18123');
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(page.getByRole('status').filter({ hasText: 'Saved and applied.' })).toBeVisible();
	expect(api.rules[0].listen.port).toBe(18123);
	expect(api.writes).toHaveLength(1);

	// The stale answer (port 18097) arrives now: it must not turn into a second write.
	release();
	await page.waitForTimeout(500);
	expect(api.writes).toHaveLength(1);
	expect(api.rules[0].listen.port).toBe(18123);
	expect(api.rules[0].disabled).toBeUndefined();
	await expect(port).toHaveValue('18123');
	expect(
		await page.getByRole('status').filter({ hasText: 'Saved and applied.' }).count()
	).toBeLessThanOrEqual(1);
	await expect(page.getByRole('alert')).toHaveCount(0);
});

test('a list answer that predates an accepted write cannot undo it: a switch answered while the re-read after a delete is still open', async ({
	page,
	api,
	failures
}) => {
	// The superseded re-read is abandoned; Chrome reports the aborted fetch as a failed request.
	failures.allow = (entry) =>
		entry.startsWith('requestfailed: ') && entry.endsWith('/apis/configs/rules');
	await page.goto('/');
	const cards = page.getByRole('article');
	await expect(cards).toHaveCount(4);
	const section = page.getByRole('main').locator('section[aria-label="Rules"]');
	const confirmDialog = page.locator('dialog[open][data-confirm]');
	// The re-read after the delete is slow; its payload is fixed when the request arrives.
	let release!: () => void;
	api.delay.set(
		'GET /apis/configs/rules',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await cards.nth(0).getByRole('button', { name: 'Delete' }).click();
	await expect(confirmDialog).toContainText('Delete rule "office"?');
	await confirmDialog.getByRole('button', { name: 'Delete' }).click();
	await expect(cards).toHaveCount(3);
	await expect(cards.locator('header a')).toHaveText(['mirror', 'db-tunnel', 'lab']);
	await expect.poll(() => count(api, 'GET /apis/configs/rules')).toBe(2);
	await expect(section).toHaveAttribute('aria-busy', 'true');

	// Meanwhile mirror is switched off and the backend confirms it.
	const mirror = cards.nth(0);
	const toggle = mirror.getByRole('switch', { name: 'Enabled' });
	await toggle.click();
	await expect(toggle).not.toBeChecked();
	await expect(toggle).toBeEnabled();
	await expect(mirror.locator('[data-state]')).toHaveText('Disabled');
	expect(api.rules.map((rule) => rule.name)).toEqual(['mirror', 'db-tunnel', 'lab']);
	expect(api.rules[0].disabled).toBe(true);
	expect(api.writes.map((write) => `${write.method} ${write.path}`)).toEqual([
		'DELETE /apis/configs/rules/office',
		'PUT /apis/configs/rules/mirror'
	]);

	// The slow answer (mirror still enabled) arrives now: it is superseded, not applied.
	release();
	await page.waitForTimeout(500);
	await expect(toggle).not.toBeChecked();
	await expect(toggle).toBeEnabled();
	await expect(mirror.locator('[data-state]')).toHaveText('Disabled');
	await expect(mirror.getByRole('button', { name: 'Delete' })).toBeEnabled();
	await expect(cards.locator('header a')).toHaveText(['mirror', 'db-tunnel', 'lab']);
	await expect(section).toHaveAttribute('aria-busy', 'false');
	await expect(kpi(page, 'rules')).toHaveText('0 Running');
	await expect(kpi(page, 'rule-states')).toHaveText('3 configured · 1 Retrying · 2 Disabled');
	await expect(page.getByRole('status').filter({ hasText: 'Rule deleted.' })).toBeVisible();
	await expect(page.getByRole('status').filter({ hasText: 'Saved and applied.' })).toBeVisible();
	await expect(page.getByRole('alert')).toHaveCount(0);
	expect(api.writes).toHaveLength(2);
	// What the overview shows is what the backend stores.
	expect(
		await cards
			.getByRole('switch', { name: 'Enabled' })
			.evaluateAll((elements) => elements.map((element) => (element as HTMLInputElement).checked))
	).toEqual(api.rules.map((rule) => !rule.disabled));
});

test('Back while a delete question is open leaves the overview and closes the question unanswered', async ({
	page,
	api
}) => {
	await page.goto('/#/hosts');
	await page.goto('/#/');
	const cards = page.getByRole('article');
	await expect(cards).toHaveCount(4);
	const confirmDialog = page.locator('dialog[open][data-confirm]');
	await cards.nth(0).getByRole('button', { name: 'Delete' }).click();
	await expect(confirmDialog).toContainText('Delete rule "office"?');
	await expect(page.getByRole('dialog', { name: 'Delete rule "office"?' })).toBeVisible();
	await page.goBack();
	await expect(page).toHaveURL(/#\/hosts$/);
	await expect(heading(page)).toHaveText('Proxy Servers');
	await expect(confirmDialog).toHaveCount(0);
	expect(api.writes).toEqual([]);
});

test('a delete question cancelled from the keyboard gives focus back to Delete', async ({
	page
}) => {
	await page.goto('/');
	const cards = page.getByRole('article');
	await expect(cards).toHaveCount(4);
	const remove = cards.nth(0).getByRole('button', { name: 'Delete' });
	await remove.focus();
	await page.keyboard.press('Enter');
	const question = page.getByRole('dialog', { name: 'Delete rule "office"?' });
	await expect(question).toBeVisible();
	await expect(question.getByRole('button', { name: 'Cancel' })).toBeFocused();
	await page.keyboard.press('Escape');
	await expect(question).toBeHidden();
	await expect(remove).toBeEnabled();
	await expect(remove).toBeFocused();
});
