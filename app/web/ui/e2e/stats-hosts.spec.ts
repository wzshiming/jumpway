import { hostsTotals } from './fixtures/api.ts';
import { expectMetricsFit } from './fixtures/statsLayout.ts';
import { detailsOf, FIXED_NOW, heading, hostRows, hover, tooltip } from './fixtures/statsPage.ts';
import { expect, test } from './fixtures/test.ts';

// Hosts (#/hosts) in real Chrome against the mocked snapshot: aggregation by hostname, search,
// sorting and keyed rows across polls.

test('#/hosts search matches host names and endpoint labels; sorting by host name orders alphabetically', async ({
	page
}) => {
	await page.goto('/#/hosts');
	const names = () =>
		hostRows(page).evaluateAll((rows) => rows.map((row) => (row as HTMLElement).dataset.host));
	await expect(hostRows(page)).toHaveCount(4);
	await expect(page.locator('[data-host-count]')).toHaveCount(0);
	const search = page.getByRole('searchbox', { name: 'Search' });
	await search.fill('bastion');
	await expect.poll(names).toEqual(['bastion.example', 'bastion-2.example']);
	await expect(page.locator('[data-host-count]')).toHaveText('2 of 4 hosts');
	await search.fill('socks5');
	await expect.poll(names).toEqual(['hop-a.example']);
	await search.fill('zzz');
	await expect(hostRows(page)).toHaveCount(0);
	await expect(page.getByRole('main')).toContainText('No matches');
	await page.getByRole('button', { name: 'Clear search' }).click();
	await expect.poll(names).toEqual(hostsTotals.order);
	await expect(page.locator('[data-host-count]')).toHaveCount(0);

	const sortBy = page.getByRole('combobox', { name: 'Sort by' });
	const direction = page.getByRole('button', { name: /^(Ascending|Descending)$/ });
	await expect(sortBy).toHaveValue('traffic');
	await expect(direction).toHaveAccessibleName('Descending');
	await sortBy.selectOption('host');
	await expect
		.poll(names)
		.toEqual(['hop-a.example', 'edge.example', 'bastion.example', 'bastion-2.example']);
	await direction.click();
	await expect(direction).toHaveAccessibleName('Ascending');
	await expect
		.poll(names)
		.toEqual(['bastion-2.example', 'bastion.example', 'edge.example', 'hop-a.example']);
	await sortBy.selectOption('traffic');
	await expect.poll(names).toEqual([...hostsTotals.order].reverse());
	await direction.click();
	await expect.poll(names).toEqual(hostsTotals.order);
	await expectMetricsFit(page, 'hosts-sorted');
});

test('#/hosts aggregates by hostname: weighted latency, upper-bound peaks, stats links and endpoint chips', async ({
	page,
	api
}) => {
	await page.clock.setFixedTime(FIXED_NOW);
	await page.goto('/#/hosts');
	await expect(heading(page)).toHaveText('Proxy Servers');
	await expect(hostRows(page)).toHaveCount(4);
	await expect(page.getByRole('main').locator('table')).toHaveCount(0);
	await expect(hostRows(page).locator('[data-host-name]')).toHaveText(hostsTotals.order);
	const bastion = hostRows(page).nth(1);
	// Usage links live in their own line beside the toggle, never inside it.
	await expect(bastion.locator('[data-usage] a')).toHaveText(['office', 'mirror']);
	await expect(bastion.locator('[data-usage] a').nth(0)).toHaveAttribute(
		'href',
		'#/stats?rule=office'
	);
	await expect(bastion.locator('button a')).toHaveCount(0);
	await expect(bastion.locator('[data-endpoints]')).toHaveText('1');
	await expect(bastion.locator('[data-usage] + dl')).toHaveText(/Endpoints\s+1/);
	// The band is visible while collapsed: eight values, summed peaks labelled and explained.
	const block = bastion.locator('[data-stats]').first();
	const band = block.locator('[data-traffic]');
	await expect(band.locator('[data-metric="rate_down"]')).toHaveText('785.3 KB/s');
	await expect(band.locator('[data-metric="down"]')).toHaveText(hostsTotals.bastionDown);
	await expect(band.locator('[data-metric="peak_rate_down"]')).toHaveText(
		hostsTotals.bastionPeakDown
	);
	await expect(block.locator('[data-connections] dd')).toHaveText(hostsTotals.bastionConnections);
	await expect(block.locator('[data-latency] dd')).toHaveText(
		'18.4 ms / ' + hostsTotals.bastionAvgLatency
	);
	await expect(band.locator('dt').nth(1)).toHaveText('peak (sum)');
	await hover(page, band.locator('[data-metric="peak_rate_down"]'));
	await expect(tooltip(page)).toHaveText('Sum of endpoint peaks — an upper bound');
	await expectMetricsFit(page, 'hosts-collapsed');

	await bastion.getByRole('button', { name: 'Expand: bastion.example' }).click();
	const toggle = bastion.getByRole('button', { name: 'Collapse: bastion.example' });
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');
	const details = await detailsOf(page, toggle);
	await expect(details.locator('[data-stats]')).toHaveCount(0);
	const endpoints = details.locator('[data-endpoint-row]');
	await expect(endpoints).toHaveCount(1);
	await expect(endpoints.locator('[data-endpoint]')).toHaveText('ssh://bastion.example:22');
	await expect(endpoints.locator('[data-use]')).toHaveText([
		'office · Exit chain · Hop 2',
		'mirror · Exit chain · Hop 1'
	]);
	await expect(bastion.locator('[data-metric]')).toHaveCount(8);
	await hover(page, endpoints.locator('[data-endpoint]'));
	await expect(tooltip(page)).toHaveText('ssh://xxxxx@bastion.example:22');
	await expectMetricsFit(page, 'hosts-expanded');

	const urls = api.snapshot.rules![0].forward![1].urls!;
	const additional = structuredClone(urls[0]);
	additional.url = 'ssh://ops@bastion.example:2222';
	additional.stats.down = 2048;
	urls.push(additional);
	await expect(endpoints).toHaveCount(2);
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');
	await expect(endpoints.locator('[data-metric="down"]')).toHaveText([
		hostsTotals.bastionDown,
		'2.0 KB'
	]);
	await expect(endpoints.locator('[data-metric]')).toHaveCount(16);
	await expect(
		endpoints.locator('[data-connections], [data-latency], [data-failures]')
	).toHaveCount(6);
	await expectMetricsFit(page, 'hosts-multiple-endpoints');
	urls.pop();
	await expect(endpoints).toHaveCount(1);
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');
	await expect(details.locator('[data-stats], [data-metric]')).toHaveCount(0);
	await expect(bastion.locator('[data-metric]')).toHaveCount(8);

	// Following a usage link lands on statistics with that rule expanded, not on the editor.
	await bastion.locator('[data-usage] a').nth(1).click();
	await expect(page).toHaveURL(/#\/stats\?rule=mirror$/);
	await expect(page.getByRole('button', { name: 'Collapse: mirror' })).toBeFocused();
});

test('a focused host toggle keeps focus, state and tooltip when a poll re-sorts its row; a removed host gives focus up', async ({
	page,
	api
}) => {
	await page.goto('/#/hosts');
	await expect(hostRows(page)).toHaveCount(4);
	const order = () =>
		hostRows(page).evaluateAll((rows) => rows.map((row) => (row as HTMLElement).dataset.host));
	expect(await order()).toEqual(hostsTotals.order);
	const row = page.locator('article[data-host="bastion-2.example"]');
	await row.getByRole('button', { name: 'Expand: bastion-2.example' }).click();
	// Park the pointer off the items so nothing sliding under it re-owns the tooltip.
	await heading(page).hover();
	const nav = page
		.getByRole('navigation', { name: 'Navigation' })
		.getByRole('link', { name: 'Proxy Servers' });
	// The click left the toggle focused; refocusing it from elsewhere shows its tooltip.
	await nav.focus();
	const toggle = row.getByRole('button', { name: 'Collapse: bastion-2.example' });
	await toggle.focus();
	await expect(toggle).toBeFocused();
	await expect(tooltip(page)).toHaveText('Collapse: bastion-2.example');
	await toggle.evaluate((element) => ((element as HTMLElement).dataset.marker = 'kept'));
	const details = await detailsOf(page, toggle);
	await expect(details).toBeVisible();

	// Its endpoint's download total grows past every other host: the next poll moves the row first.
	api.snapshot.rules![0].forward![1].urls![1].stats.down = 300_000_000;
	await expect
		.poll(order)
		.toEqual(['bastion-2.example', 'hop-a.example', 'bastion.example', 'edge.example']);
	await expect(toggle).toBeFocused();
	await expect(toggle).toHaveAttribute('data-marker', 'kept');
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');
	await expect(details).toBeVisible();
	await expect(tooltip(page)).toHaveText('Collapse: bastion-2.example');
	// The tooltip followed the button to its new row instead of floating over the old one.
	const gap = await page.evaluate(() => {
		const button = document.activeElement!.getBoundingClientRect();
		const tip = document.getElementById('tooltip')!.getBoundingClientRect();
		return tip.top - button.bottom;
	});
	expect(gap).toBeGreaterThanOrEqual(0);
	expect(gap).toBeLessThan(12);

	// Focus outside the rows is not touched by a re-sort.
	await nav.focus();
	api.snapshot.rules![0].forward![1].urls![1].stats.down = 25_000_000;
	await expect.poll(order).toEqual(hostsTotals.order);
	await expect(nav).toBeFocused();

	// The host's only URL disappears: focus is not sent back to the detached button.
	await toggle.focus();
	await expect(toggle).toBeFocused();
	api.snapshot.rules![0].forward![1].urls!.splice(1, 1);
	await expect(row).toHaveCount(0);
	await expect
		.poll(async () => await order())
		.toEqual(['hop-a.example', 'bastion.example', 'edge.example']);
	expect(await page.evaluate(() => document.activeElement === document.body)).toBe(true);
	await expect(tooltip(page)).toHaveCount(0);
});
