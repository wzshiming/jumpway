import { FIXED_NOW, heading } from './fixtures/statsPage.ts';
import { expect, test } from './fixtures/test.ts';

// Targets (#/targets) in real Chrome against the mocked snapshot: rule targets grouped by host, the
// addresses local processes reach directly, and the warning when the sockets cannot be read.

test("#/targets groups every rule's targets by host with their addresses, transports and exits", async ({
	page
}) => {
	await page.goto('/#/targets');
	await expect(heading(page)).toHaveText('Destinations');
	const rows = page.locator('article[data-target-host-row]');
	const names = () =>
		rows.evaluateAll((items) => items.map((item) => (item as HTMLElement).dataset.targetHostRow));
	await expect.poll(names).toContain('example.com');
	await expect.poll(names).toContain('10.0.0.5');
	const example = rows.filter({
		has: page.locator('[data-host-name]', { hasText: /^example\.com$/ })
	});
	await example.getByRole('button', { name: 'Expand: example.com' }).click();
	const address = example.locator('[data-address-row]').first();
	await expect(address.locator('[data-address]')).toHaveText('example.com:443');
	await expect(address.locator('[data-network]')).toHaveText(/tcp/i);
	await expect(address.locator('[data-use]').first()).toContainText('via ');

	const search = page.getByRole('searchbox', { name: 'Search' });
	await search.fill('5432');
	await expect.poll(names).toEqual(['10.0.0.5']);
	await search.fill('zzz');
	await expect(rows).toHaveCount(0);
	await expect(page.getByRole('main')).toContainText('No matches');
	await page.goto('/?lang=zh#/targets');
	await expect(heading(page)).toHaveText('访问目标');
});

test('#/targets adds the addresses local processes reach directly, with their processes and a filter', async ({
	page,
	api
}) => {
	await page.clock.setFixedTime(FIXED_NOW);
	api.observed = {
		evicted: 0,
		targets: [
			{
				network: 'tcp',
				address: '93.184.216.35:443',
				host: 'example.com',
				processes: ['curl'],
				connections: 2,
				open: 1,
				first_seen: '2026-09-19T08:59:00Z',
				last_seen: '2026-09-19T08:59:50Z'
			},
			{
				network: 'tcp',
				address: '10.0.0.5:5432',
				processes: ['psql'],
				connections: 1,
				open: 1,
				first_seen: '2026-09-19T08:59:00Z',
				last_seen: '2026-09-19T08:59:55Z'
			},
			{
				network: 'udp',
				address: '198.51.100.53:53',
				processes: ['dig', 'systemd-resolved'],
				connections: 3,
				open: 0,
				first_seen: '2026-09-19T08:58:00Z',
				last_seen: '2026-09-19T08:59:30Z'
			}
		]
	};
	await page.goto('/#/targets');
	const rows = page.locator('article[data-target-host-row]');
	const names = () =>
		rows.evaluateAll((items) => items.map((item) => (item as HTMLElement).dataset.targetHostRow));
	await expect.poll(names).toContain('198.51.100.53');

	// Reached only directly: no rules, the processes, and what the scans saw instead of traffic.
	const direct = rows.filter({
		has: page.locator('[data-host-name]', { hasText: /^198\.51\.100\.53$/ })
	});
	await expect(direct.locator('[data-usage]')).toHaveCount(0);
	await expect(direct.locator('[data-direct]')).toHaveText('Direct');
	await expect(direct.locator('[data-observed-process]')).toHaveText(['dig', 'systemd-resolved']);
	await expect(direct.locator('[data-observed-open]').first()).toHaveText('0');
	await expect(direct.locator('[data-observed-connections]').first()).toHaveText('3');
	await expect(direct.locator('[data-stats]')).toHaveCount(0);

	// Reached through rules and directly: the direct address joins the host by its DNS name.
	const example = rows.filter({
		has: page.locator('[data-host-name]', { hasText: /^example\.com$/ })
	});
	await expect(example.locator('[data-usage]')).toBeVisible();
	await expect(example.locator('[data-observed] [data-observed-process]')).toHaveText(['curl']);
	await example.getByRole('button', { name: 'Expand: example.com' }).click();
	const observedAddress = example
		.locator('[data-address-row]')
		.filter({ has: page.locator('[data-address]', { hasText: '93.184.216.35:443' }) });
	await expect(observedAddress.locator('[data-direct]')).toBeVisible();
	await expect(observedAddress.locator('[data-use]')).toHaveCount(0);

	// One address reached through a rule and directly carries both labels and keeps its traffic.
	const both = rows.filter({ has: page.locator('[data-host-name]', { hasText: /^10\.0\.0\.5$/ }) });
	await expect(both.locator('[data-usage]')).toContainText('mirror');
	await expect(both.locator('[data-observed] [data-observed-process]')).toHaveText(['psql']);
	await expect(both.locator('[data-stats]').first()).toBeVisible();
	await both.getByRole('button', { name: 'Expand: 10.0.0.5' }).click();
	const bothAddress = both.locator('[data-address-row]');
	await expect(bothAddress).toHaveCount(1);
	await expect(bothAddress.locator('[data-use]')).toContainText('mirror');
	await expect(bothAddress.locator('[data-direct]')).toBeVisible();

	const filter = page.locator('#targets-filter');
	await filter.selectOption('direct');
	await expect.poll(names).toEqual(['example.com', '10.0.0.5', '198.51.100.53']);
	await filter.selectOption('rules');
	await expect.poll(names).not.toContain('198.51.100.53');
	await expect.poll(names).toContain('10.0.0.5');
	await filter.selectOption('');
	const search = page.getByRole('searchbox', { name: 'Search' });
	await search.fill('systemd');
	await expect.poll(names).toEqual(['198.51.100.53']);
	// Clearing the filters puts back the route filter and the search together.
	await filter.selectOption('rules');
	await expect(page.locator('main [data-empty="filtered"]')).toContainText('No matches');
	await page.getByRole('button', { name: 'Clear filters' }).click();
	await expect(filter).toHaveValue('');
	await expect(search).toHaveValue('');
	await expect.poll(names).toContain('198.51.100.53');
});

test('#/targets keeps the rule targets behind a warning when the sockets cannot be read', async ({
	page,
	api,
	failures
}) => {
	failures.allow = (entry) =>
		entry.includes('/apis/processes/targets') || entry.includes('ERR_CONNECTION_REFUSED');
	api.down.add('/apis/processes/targets');
	await page.goto('/#/targets');
	await expect(page.locator('article[data-target-host-row]').first()).toBeVisible();
	const banner = page.getByRole('main').getByRole('alert');
	await expect(banner).toContainText("Could not read this machine's sockets");
	api.down.delete('/apis/processes/targets');
	await banner.getByRole('button', { name: 'Retry' }).click();
	await expect(banner).toHaveCount(0);
});
