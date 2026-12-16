import type { Locator } from '@playwright/test';
import {
	expectColumnsAligned,
	expectMetricsFit,
	expectNoDocumentOverflow
} from './fixtures/statsLayout.ts';
import {
	confirmDialog,
	connectionRows,
	detailsOf,
	FIXED_NOW,
	heading,
	hover,
	metrics,
	ruleRows,
	tooltip,
	writes
} from './fixtures/statsPage.ts';
import { expect, test } from './fixtures/test.ts';
import { count } from './mockApi.ts';

// Statistics (#/stats) in real Chrome against the mocked snapshot: fixture values per rule,
// expansion, search and sorting, ?rule= focus, reset, a failing poll and the loading skeleton.

test('#/stats shows fixture values per rule; expanding reveals the full band, true hop peaks, URL tooltips and targets', async ({
	page,
	api
}) => {
	await page.clock.setFixedTime(FIXED_NOW);
	await page.goto('/#/stats');
	await expect(heading(page)).toHaveText('Traffic by Rule');
	await expect(page).toHaveTitle('Traffic by Rule · JumpWay');
	await expect(ruleRows(page)).toHaveCount(4);
	await expect(page.getByRole('main').locator('table')).toHaveCount(0);
	await expect(page.getByRole('main')).toContainText('Since');
	await expect(
		page.getByRole('main').getByRole('link', { name: 'Prometheus metrics' })
	).toHaveAttribute('href', '/metrics');

	// Collapsed: identity, state, mode, address and the full band — four labelled columns of
	// upload over download, then connections, latency and failures.
	const office = ruleRows(page).nth(0);
	await expect(office.locator('[data-state]')).toHaveText('Running');
	await expect(office.locator('[data-mode]')).toHaveText('Proxy');
	await expect(office.locator('[data-address]')).toHaveText('127.0.0.1:18097');
	const block = office.locator('[data-stats]').first();
	const band = block.locator('[data-traffic]');
	await expect(block.locator('dt')).toHaveText([
		'now',
		'peak',
		'total',
		'last',
		/Connections\s+Active \/ total/,
		/Latency\s+Last \/ average/,
		/Failures\s+Failed \/ attempted/
	]);
	await expect(metrics(band)).toHaveText([
		'12.0 KB/s',
		'1.0 MB/s',
		'64.0 KB/s',
		'4.0 MB/s',
		'5.0 MB',
		'100.0 MB',
		'—',
		'—'
	]);
	await expect(band.locator('[data-column="total"] [data-metric]')).toHaveText([
		'5.0 MB',
		'100.0 MB'
	]);
	await expect(block.locator('[data-connections] a')).toHaveText('3 / 120');
	await expect(block.locator('[data-connections] a')).toHaveAttribute(
		'href',
		'#/connections?rule=office'
	);
	await expect(block.locator('[data-latency] dd')).toHaveText('41.2 ms / 38.7 ms');
	await expect(block.locator('[data-failures] dd')).toHaveText('2 / 118');
	const mirror = ruleRows(page).nth(1);
	await expect(mirror.locator('[data-mode]')).toHaveText('Port forward');
	await expect(mirror.locator('[data-address]')).toHaveText(
		/127\.0\.0\.1:18098\s+→ 10\.0\.0\.5:5432/
	);
	await expect(ruleRows(page).nth(2).locator('[data-state]')).toHaveText('Retrying (3)');
	await expect(ruleRows(page).nth(2).locator('[data-mode]')).toHaveText('Port forward · remote');
	await expect(ruleRows(page).nth(2).locator('[data-latency] dd')).toHaveText('— / —');
	await expect(ruleRows(page).nth(3).locator('[data-state]')).toHaveText('Disabled');
	await expect(metrics(ruleRows(page).nth(3).locator('[data-traffic]'))).toHaveText(
		Array(8).fill('—')
	);
	await expectMetricsFit(page, 'stats-collapsed');
	await expectColumnsAligned(page, 'stats-collapsed');

	// The toggle renames itself on expansion, so it is located by its aria-controls. It holds
	// no link: the rule name stays a link beside it.
	const toggle = office.locator('[data-header-toggle]');
	await expect(toggle).toHaveAccessibleName('Expand: office');
	await expect(toggle).toHaveAttribute('aria-expanded', 'false');
	await expect(toggle.locator('a')).toHaveCount(0);
	await expect(office.getByRole('link', { name: 'office' })).toHaveAttribute(
		'href',
		'#/stats?rule=office'
	);
	await toggle.click();
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');
	await expect(toggle).toHaveAccessibleName('Collapse: office');
	const details = await detailsOf(page, toggle);
	await expect(details).toBeVisible();
	// The expansion is the chain: two hops, three URLs and three targets carry statistics, nothing else does.
	await expect(details.locator('[data-stats]')).toHaveCount(8);
	expect(
		await details
			.locator('[data-metric]')
			.evaluateAll((all) =>
				all.every((element) => element.closest('[data-hop-stats], [data-url], [data-target]'))
			)
	).toBe(true);
	await expect(metrics(band)).toHaveCount(8);
	await expectMetricsFit(page, 'stats-expanded');

	const stages = details.getByRole('list', { name: 'Chain' }).locator('> li');
	await expect(stages.locator('> div > p:first-child')).toHaveText([
		'Clients',
		'This machine',
		'Hop 2 · entry node · dialed from this machine',
		'Hop 1 · exit node',
		'Targets'
	]);
	const entry = stages.nth(2);
	await expect(entry.locator('[data-parent]')).toHaveText('via this machine');
	// The hop peak is the server's measured peak (4.1 MB/s), not the 5.7 MB/s sum of its URL peaks.
	await expect(entry.locator('[data-hop-stats] [data-metric="peak_rate_down"]')).toHaveText(
		'4.1 MB/s'
	);
	await expect(entry.locator('[data-url] [data-endpoint]')).toHaveText([
		'ssh://bastion.example:22',
		'ssh://bastion-2.example:22'
	]);
	await expect(entry.locator('[data-url]').nth(1).locator('[data-metric="last_down"]')).toHaveText(
		'15 min ago'
	);
	await expect(entry.locator('[data-url]').nth(1).locator('[data-connections] dd')).toHaveText(
		'1 / 3'
	);
	await hover(page, entry.locator('[data-url] [data-endpoint]').nth(0));
	await expect(tooltip(page)).toHaveText('ssh://xxxxx@bastion.example:22');
	await expect(stages.nth(3).locator('[data-parent]')).toHaveText('via Hop 2');
	await expect(stages.nth(3).locator('[data-endpoint]')).toHaveText('socks5://hop-a.example:1080');
	expect(await page.content()).not.toContain('demo:placeholder');
	await expect(stages.nth(4)).toContainText('3 distinct targets');
	await expect(stages.nth(4).getByRole('link', { name: '3 connections' })).toHaveAttribute(
		'href',
		'#/connections?rule=office'
	);
	// The targets themselves: most recently active first, the never-active one last, each with
	// the hop it was reached through and its own counters; three older ones were dropped.
	await expect(stages.nth(4).locator('[data-evicted]')).toHaveText(
		/3 older targets were dropped from this list/
	);
	const targets = stages.nth(4).locator('[data-target]');
	await expect(targets.locator('[data-target-address]')).toHaveText([
		'cdn.example.net:443',
		'example.com:443',
		'10.1.2.3:8080'
	]);
	await expect(targets.locator('[data-via]')).toHaveText([
		'via ssh://bastion-2.example:22',
		'via ssh://bastion.example:22'
	]);
	await expect(targets.nth(2).locator('[data-via]')).toHaveCount(0);
	await hover(page, targets.nth(1).locator('[data-via] [data-proxy-ref]'));
	await expect(tooltip(page)).toHaveText('ssh://xxxxx@bastion.example:22');
	await expect(targets.nth(1).locator('[data-metric="down"]')).toHaveText('57.2 MB');
	await expect(targets.nth(1).locator('[data-failures] dd')).toHaveText('2 / 80');
	await expect(targets.nth(0).locator('[data-latency] dd')).toHaveText('22.0 ms / 24.5 ms');
	await expect(stages.nth(4).locator('[data-targets-more]')).toHaveCount(0);
	await hover(page, stages.nth(4).getByRole('button', { name: 'About Targets' }));
	await expect(tooltip(page)).toContainText('at most 1000 targets');
	expect(await page.content()).not.toContain('ops@');

	// Items and the expansion survive polls unchanged; a changed value shows up within a poll.
	const marked = await office.evaluate((row) => ((row as HTMLElement).dataset.marker = 'kept'));
	expect(marked).toBe('kept');
	api.snapshot.rules![0].stats.rate_up = 24_576;
	await expect(band.locator('[data-metric="rate_up"]')).toHaveText('24.0 KB/s');
	await expect(office).toHaveAttribute('data-marker', 'kept');
	await expect(details).toBeVisible();

	// The band sits below the toggle's surface: clicking it toggles nothing.
	const bandBox = (await band.boundingBox())!;
	await page.mouse.click(bandBox.x + bandBox.width - 4, bandBox.y + bandBox.height / 2);
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');

	// Keyboard: Space on the toggle collapses, Enter re-opens; several items stay open at once.
	await toggle.focus();
	await page.keyboard.press('Space');
	await expect(toggle).toHaveAttribute('aria-expanded', 'false');
	await expect(details).toHaveCount(0);
	await page.keyboard.press('Enter');
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');
	await mirror.locator('[data-header-toggle]').click();
	await expect(mirror.locator('[data-header-toggle]')).toHaveAttribute('aria-expanded', 'true');
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');
	// Clicking the header surface (not the chevron) toggles too: the button stretches over it.
	const surface = (await mirror.locator('[data-mode]').boundingBox())!;
	await page.mouse.click(surface.x + surface.width / 2, surface.y + surface.height / 2);
	await expect(mirror.locator('[data-header-toggle]')).toHaveAttribute('aria-expanded', 'false');

	// The rule links stay inside statistics: only the query changes, nothing remounts.
	await mirror.getByRole('link', { name: 'mirror' }).click();
	await expect(page).toHaveURL(/#\/stats\?rule=mirror$/);
	await expect(mirror.getByRole('button', { name: 'Collapse: mirror' })).toBeFocused();
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');
	expect(count(api, 'GET /apis/configs/rules')).toBe(1);
});

test('#/stats search narrows the rules by name, address or target and clearing restores them; sorting by a counter reorders and the direction button flips it', async ({
	page,
	api
}) => {
	await page.goto('/#/stats');
	const names = () =>
		ruleRows(page).evaluateAll((rows) => rows.map((row) => (row as HTMLElement).dataset.rule));
	await expect(ruleRows(page)).toHaveCount(4);
	await expect(page.locator('[data-rule-count]')).toHaveCount(0);
	const search = page.getByRole('searchbox', { name: 'Search' });
	await expect(page.getByRole('button', { name: 'Clear search' })).toHaveCount(0);
	await search.fill('tun');
	await expect(ruleRows(page)).toHaveCount(1);
	await expect.poll(names).toEqual(['db-tunnel']);
	await expect(page.locator('[data-rule-count]')).toHaveText('1 of 4 rules');
	// The forward target is searched too.
	await search.fill('5432');
	await expect.poll(names).toEqual(['mirror', 'db-tunnel']);
	await search.fill('zzz');
	await expect(ruleRows(page)).toHaveCount(0);
	await expect(page.getByRole('main')).toContainText('No matches');
	await expect(page.locator('[data-rule-count]')).toHaveText('0 of 4 rules');
	await page.getByRole('button', { name: 'Clear search' }).click();
	await expect(search).toHaveValue('');
	await expect(ruleRows(page)).toHaveCount(4);
	await expect(page.locator('[data-rule-count]')).toHaveCount(0);
	await expect.poll(names).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);

	// Configured order by default; the download total reorders, ascending first, then flipped.
	const sortBy = page.getByRole('combobox', { name: 'Sort by' });
	const direction = page.getByRole('button', { name: /^(Ascending|Descending)$/ });
	await expect(sortBy).toHaveValue('configured');
	await expect(direction).toHaveAccessibleName('Ascending');
	await sortBy.selectOption('down');
	await expect.poll(names).toEqual(['db-tunnel', 'lab', 'mirror', 'office']);
	await direction.click();
	await expect(direction).toHaveAccessibleName('Descending');
	await expect.poll(names).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);
	// A poll that changes the counters moves the rows, keeping their elements and expansion.
	const mirror = page.locator('article[data-rule="mirror"]');
	await mirror.getByRole('button', { name: 'Expand: mirror' }).click();
	await mirror.evaluate((row) => ((row as HTMLElement).dataset.marker = 'kept'));
	api.snapshot.rules![1].stats.down = 500_000_000;
	await expect.poll(names).toEqual(['mirror', 'office', 'db-tunnel', 'lab']);
	await expect(mirror).toHaveAttribute('data-marker', 'kept');
	await expect(mirror.locator('[data-header-toggle]')).toHaveAttribute('aria-expanded', 'true');
	await sortBy.selectOption('dial_failures');
	await expect.poll(names).toEqual(['db-tunnel', 'office', 'mirror', 'lab']);
	await sortBy.selectOption('configured');
	await expect.poll(names).toEqual(['lab', 'db-tunnel', 'mirror', 'office']);
	await direction.click();
	await expect.poll(names).toEqual(['office', 'mirror', 'db-tunnel', 'lab']);
	// The controls stay usable at a phone width.
	await page.setViewportSize({ width: 375, height: 800 });
	await expect(search).toBeVisible();
	await expect(sortBy).toBeVisible();
	await expect(direction).toBeVisible();
	await expectNoDocumentOverflow(page, 'stats-controls-375');
});

test('?rule= pre-expands and focuses once; polls leave focus alone', async ({ page, api }) => {
	await page.goto('/#/stats?rule=db-tunnel');
	await expect(page).toHaveURL(/#\/stats\?rule=db-tunnel$/);
	const toggle = page.getByRole('button', { name: 'Collapse: db-tunnel' });
	await expect(toggle).toBeFocused();
	const stages = page.getByRole('list', { name: 'Chain' }).locator('> li');
	await expect(stages).toHaveText([
		/Clients\s+0\.0\.0\.0:18099/,
		/Hop 1 · binds the port · dialed from this machine/,
		/This machine/,
		/Direct/,
		/Targets\s+127\.0\.0\.1:5432\s+No connections yet/
	]);
	await expect(stages.nth(1).locator('[data-failures] dd').first()).toHaveText('3 / 3');
	await expectMetricsFit(page, 'stats-deep-link');

	const link = page.getByRole('main').getByRole('link', { name: 'Prometheus metrics' });
	await link.focus();
	const polls = count(api, 'GET /apis/stats');
	await expect.poll(() => count(api, 'GET /apis/stats')).toBeGreaterThan(polls + 1);
	await expect(link).toBeFocused();
});

test('rules named like Object.prototype members expand and focus from ?rule= once their row exists', async ({
	page,
	api
}) => {
	const listen = (port: number) => ({ host: '127.0.0.1', port });
	api.rules.push(
		{ name: 'toString', listen: listen(18101), forward: {} },
		{ name: '__proto__', listen: listen(18102), forward: {} },
		{ name: 'constructor', listen: listen(18103), forward: {} }
	);
	let release!: () => void;
	api.delay.set('GET /apis/configs/rules', new Promise<void>((resolve) => (release = resolve)));
	await page.goto('/#/stats?rule=toString');
	// The snapshot's rules are rows before the config answers; the deep-linked one is not yet.
	await expect(ruleRows(page)).toHaveCount(3);
	expect(await page.evaluate(() => document.activeElement === document.body)).toBe(true);
	release();
	await expect(ruleRows(page)).toHaveCount(7);
	const toggle = page.getByRole('button', { name: 'Collapse: toString' });
	await expect(toggle).toBeFocused();
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');
	await expect(page.getByRole('button', { name: 'Expand: __proto__' })).toHaveAttribute(
		'aria-expanded',
		'false'
	);

	await page
		.locator('article[data-rule="__proto__"]')
		.getByRole('link', { name: '__proto__' })
		.click();
	await expect(page).toHaveURL(/#\/stats\?rule=__proto__$/);
	await expect(page.getByRole('button', { name: 'Collapse: __proto__' })).toBeFocused();
	await page.goBack();
	await expect(page).toHaveURL(/#\/stats\?rule=toString$/);
	await expect(toggle).toBeFocused();
	await page
		.locator('article[data-rule="constructor"]')
		.getByRole('link', { name: 'constructor' })
		.click();
	await expect(page.getByRole('button', { name: 'Collapse: constructor' })).toBeFocused();
	expect(count(api, 'GET /apis/configs/rules')).toBe(1);
});

test('reset asks first; accepting DELETEs /apis/stats and the pages show the zeroed snapshot', async ({
	page,
	api
}) => {
	await page.goto('/#/connections');
	await expect(connectionRows(page)).toHaveCount(4);
	await page.getByRole('button', { name: 'Reset statistics' }).click();
	await expect(confirmDialog(page)).toContainText('Reset statistics for all rules?');
	await confirmDialog(page).getByRole('button', { name: 'Cancel' }).click();
	await expect(confirmDialog(page)).toHaveCount(0);
	expect(api.writes).toEqual([]);

	await page.getByRole('button', { name: 'Reset statistics' }).click();
	await confirmDialog(page).getByRole('button', { name: 'Confirm' }).click();
	await expect(page.getByRole('status').filter({ hasText: 'Statistics reset.' })).toBeVisible();
	expect(writes(api)).toEqual(['DELETE /apis/stats']);
	// Live connections survive a reset with their counters back at zero, like the backend.
	await expect(connectionRows(page)).toHaveCount(4);
	await expect(connectionRows(page).nth(0).locator('[data-metric="down"]')).toHaveText('0 B');
	await expect(connectionRows(page).nth(0).locator('[data-metric="last_down"]')).toHaveText('—');
	await expect(connectionRows(page).nth(0).locator('[data-metric="peak_rate_down"]')).toHaveText(
		'0 B/s'
	);

	await page
		.getByRole('navigation', { name: 'Navigation' })
		.getByRole('link', { name: 'Traffic by Rule' })
		.click();
	// Every level of the rule shows the zeroed counters: its own band and, expanded, the chain's.
	const office = ruleRows(page).nth(0);
	const block = office.locator('[data-stats]').first();
	await expect(block.locator('[data-metric="down"]')).toHaveText('0 B');
	await expect(block.locator('[data-connections] dd')).toHaveText('0 / 0');
	await office.locator('[data-header-toggle]').click();
	const details = await detailsOf(page, office.locator('[data-header-toggle]'));
	await expect(details.locator('[data-hop-stats] [data-metric="down"]')).toHaveText(['0 B', '0 B']);
	await expect(details.locator('[data-url] [data-metric="down"]')).toHaveText([
		'0 B',
		'0 B',
		'0 B'
	]);
	await page.getByRole('button', { name: 'Reset statistics' }).click();
	await confirmDialog(page).getByRole('button', { name: 'Cancel' }).click();
	expect(writes(api)).toEqual(['DELETE /apis/stats']);
});

test('a failing poll keeps the items behind a retry banner; polling stops off the statistics pages', async ({
	page,
	api,
	failures
}) => {
	failures.allow = (entry) =>
		entry.includes('/apis/stats') || entry.includes('ERR_CONNECTION_REFUSED');
	await page.goto('/#/stats');
	await expect(ruleRows(page)).toHaveCount(4);
	api.down.add('/apis/stats');
	const banner = page.getByRole('main').getByRole('alert');
	await expect(banner).toContainText('Cannot reach JumpWay.');
	await expect(ruleRows(page)).toHaveCount(4);
	await expect(ruleRows(page).nth(0).locator('[data-metric="rate_up"]')).toHaveText('12.0 KB/s');
	api.down.delete('/apis/stats');
	await banner.getByRole('button', { name: 'Retry' }).click();
	await expect(banner).toHaveCount(0);

	await page
		.getByRole('navigation', { name: 'Navigation' })
		.getByRole('link', { name: 'Web UI' })
		.click();
	await expect(heading(page)).toHaveText('Web UI');
	const settled = count(api, 'GET /apis/stats');
	await page.waitForTimeout(2_500);
	expect(count(api, 'GET /apis/stats')).toBe(settled);
});

test('#/stats holds three row skeletons behind a busy section until the snapshot answers, fitting a phone and a desktop', async ({
	page,
	api
}) => {
	await page.setViewportSize({ width: 375, height: 800 });
	let release!: () => void;
	const held = new Promise<void>((resolve) => {
		release = resolve;
	});
	api.delay.set('GET /apis/stats', held);
	api.delay.set('GET /apis/configs/rules', held);
	await page.goto('/#/stats');
	const section = page.locator('section[aria-label="Statistics"]');
	const skeletonRows = section.locator('[data-skeleton-row]');
	await expect(section).toHaveAttribute('aria-busy', 'true');
	await expect(skeletonRows).toHaveCount(3);
	await expect(skeletonRows.first().locator('[data-skeleton]').first()).toBeVisible();
	await expect(section.locator('.sr-only', { hasText: 'Loading...' })).toHaveCount(1);
	await expect(ruleRows(page)).toHaveCount(0);
	await expectNoDocumentOverflow(page, 'stats-skeleton-375');
	const shots = process.env.JW_SHOTS ? '/tmp/jw-polish-s5-shots/' : '';
	const shoot = async (name: string) => {
		if (shots) await page.screenshot({ path: shots + name + '.png', animations: 'disabled' });
	};
	await shoot('stats-skeleton-375');
	// Two metric columns on a phone, four on a desktop, like the band that follows: the four
	// placeholders take two rows, then one.
	const bandRowsOf = (row: Locator) =>
		row
			.locator('> div')
			.last()
			.locator('> div')
			.evaluateAll(
				(cells) => new Set(cells.map((cell) => Math.round(cell.getBoundingClientRect().top))).size
			);
	expect(await bandRowsOf(skeletonRows.first())).toBe(2);
	await page.setViewportSize({ width: 1280, height: 800 });
	await expect(skeletonRows).toHaveCount(3);
	await expect.poll(() => bandRowsOf(skeletonRows.first())).toBe(1);
	await expectNoDocumentOverflow(page, 'stats-skeleton-1280');
	await shoot('stats-skeleton-1280');
	release();
	await expect(ruleRows(page)).toHaveCount(4);
	await expect(page.locator('[data-skeleton], [data-skeleton-row]')).toHaveCount(0);
	await expect(section).not.toHaveAttribute('aria-busy', 'true');
	await expect(section.locator('.sr-only', { hasText: 'Loading...' })).toHaveCount(0);
	await expectNoDocumentOverflow(page, 'stats-loaded-1280');
});
