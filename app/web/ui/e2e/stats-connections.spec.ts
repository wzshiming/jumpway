import { snapshotFixture } from './fixtures/api.ts';
import {
	expectColumnsAligned,
	expectConnectionsFit,
	expectNoDocumentOverflow
} from './fixtures/statsLayout.ts';
import {
	connectionOrder,
	connectionRows,
	detailsOf,
	expected400,
	FIXED_NOW,
	heading,
	hover,
	metrics,
	ruleRows,
	tooltip,
	writes
} from './fixtures/statsPage.ts';
import { expect, test } from './fixtures/test.ts';

// Connections (#/connections) in real Chrome against the mocked snapshot: filters, sorting,
// expansion, disconnect, keyed rows across polls and the 200-row cap.

test('#/connections: filters, ?rule= preselection, sorting from the toolbar, expansion and path cards', async ({
	page
}) => {
	await page.clock.setFixedTime(FIXED_NOW);
	await page.goto('/#/connections?rule=mirror');
	await expect(page).toHaveURL(/#\/connections\?rule=mirror$/);
	await expect(heading(page)).toHaveText('Connections');
	const select = page.getByRole('combobox', { name: 'Rule' });
	await expect(select).toHaveValue('mirror');
	await expect(connectionRows(page)).toHaveCount(1);
	await expect(page.locator('[data-connection-count]')).toHaveText('1 of 4 connections');
	await select.selectOption('');
	await expect(page).toHaveURL(/#\/connections$/);
	await expect(connectionRows(page)).toHaveCount(4);
	await expect(connectionRows(page).locator('[data-target]')).toHaveText([
		'10.1.2.3:8080',
		'cdn.example.net:443',
		'example.com:443',
		'10.0.0.5:5432'
	]);
	await expect(page.locator('[data-connection-count]')).toHaveText('4 connections');
	// The same kind of item as a rule or host at every width: no table, no column headers.
	await expect(page.getByRole('main').locator('table')).toHaveCount(0);
	await expectConnectionsFit(page, 'connections-collapsed');
	await expectColumnsAligned(page, 'connections-collapsed');

	const curl = connectionRows(page).nth(2);
	// The client keeps its port beside the process; nothing about it is left for the expansion.
	await expect(curl.locator('[data-client]')).toHaveText(/127\.0\.0\.1:18094\s+curl\s+4242/);
	// The path button opens the path as a card: each proxy and the target with its own tag.
	const pathCard = page.locator('#inspect[data-inspect="path"] [data-inspect-path]');
	await hover(page, curl.getByRole('button', { name: 'Path' }));
	await expect(pathCard).toHaveText(
		'this machine → ssh://bastion.example:22 → socks5://hop-a.example:1080 → example.com:443'
	);
	await hover(page, connectionRows(page).nth(1).getByRole('button', { name: 'Path' }));
	await expect(pathCard).toHaveText(
		'this machine → ssh://bastion-2.example:22 (reused) → Hop 1 (reused) → cdn.example.net:443'
	);
	await expect(curl.locator('[data-duration]')).toHaveText('1 min 30 s');
	// The item's band: four labelled columns, upload above download, the absolute time on hover.
	await expect(curl.locator('[data-traffic] dt')).toHaveText(['now', 'peak', 'total', 'last']);
	await expect(metrics(curl.locator('[data-traffic]'))).toHaveText([
		'1.0 KB/s',
		'512.0 KB/s',
		'4.0 KB/s',
		'1.0 MB/s',
		'12.0 KB',
		'1.0 MB',
		'3 s ago',
		'2 s ago'
	]);
	await hover(page, curl.locator('[data-metric="last_down"]'));
	await expect(tooltip(page)).toHaveText(new Date('2026-09-19T08:59:58Z').toLocaleString('en'));
	await expect(curl.locator('[data-rule-link]')).toHaveAttribute('href', '#/stats?rule=office');

	// The chevron expands the item to what it lacks: the start time and the path; Space and
	// Enter work on it too, and several items stay open together. It renames itself on
	// expansion, so it is re-located by its aria-controls.
	await curl.getByRole('button', { name: 'Expand: example.com:443' }).click();
	const toggle = curl.locator('[data-header-toggle]');
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');
	await expect(toggle).toHaveAccessibleName('Collapse: example.com:443');
	const details = await detailsOf(page, toggle);
	await expect(details.locator('[data-traffic], [data-metric]')).toHaveCount(0);
	await expect(details.locator('dt')).toHaveText(['Started', 'Path']);
	await expect(details.locator('[data-started] time')).toHaveAttribute(
		'datetime',
		'2026-09-19T08:58:30.000Z'
	);
	await expect(details.locator('[data-path]')).toHaveText(
		'this machine → ssh://bastion.example:22 → socks5://hop-a.example:1080 → example.com:443'
	);
	await expect(details).not.toContainText('curl');
	await expect(details).not.toContainText('127.0.0.1');
	const expanded = page.locator('[id^="connection-details-"]');
	await expect(expanded).toHaveCount(1);
	await connectionRows(page)
		.nth(1)
		.getByRole('button', { name: 'Expand: cdn.example.net:443' })
		.focus();
	await page.keyboard.press('Space');
	await expect(expanded).toHaveCount(2);
	await expectConnectionsFit(page, 'connections-expanded');
	await expectColumnsAligned(page, 'connections-expanded');
	await page.keyboard.press('Enter');
	await expect(expanded).toHaveCount(1);
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');

	const search = page.getByRole('searchbox', { name: 'Search' });
	await expect(page.getByRole('button', { name: 'Clear search' })).toHaveCount(0);
	await search.fill('1809');
	await expect(connectionRows(page)).toHaveCount(2);
	await expect(page.locator('[data-connection-count]')).toHaveText('2 of 4 connections');
	// The expanded item keeps its detail through the filter.
	await expect(expanded).toHaveCount(1);
	await search.fill('chrome help');
	await expect(connectionRows(page)).toHaveCount(1);
	await expect(connectionRows(page).locator('[data-target]')).toHaveText('cdn.example.net:443');
	await search.fill('zzz');
	await expect(connectionRows(page)).toHaveCount(0);
	await expect(page.locator('main [data-empty="filtered"]')).toContainText('No matches');
	await page.getByRole('button', { name: 'Clear search' }).click();
	await expect(search).toHaveValue('');
	await expect(connectionRows(page)).toHaveCount(4);

	// Sorting: the select picks the key and keeps the direction; the button flips it.
	const sortBy = page.getByRole('combobox', { name: 'Sort by' });
	const direction = page.getByRole('button', { name: /^(Ascending|Descending)$/ });
	await expect(sortBy).toHaveValue('started');
	await expect(direction).toHaveAccessibleName('Descending');
	await sortBy.selectOption('target');
	await expect(direction).toHaveAccessibleName('Descending');
	await expect(connectionRows(page).locator('[data-target]')).toHaveText([
		'example.com:443',
		'cdn.example.net:443',
		'10.1.2.3:8080',
		'10.0.0.5:5432'
	]);
	await direction.click();
	await expect(direction).toHaveAccessibleName('Ascending');
	await expect(connectionRows(page).locator('[data-target]')).toHaveText([
		'10.0.0.5:5432',
		'10.1.2.3:8080',
		'cdn.example.net:443',
		'example.com:443'
	]);
	await sortBy.selectOption('rate_down');
	expect(await connectionOrder(page)).toEqual(['103', '201', '102', '101']);
	await direction.click();
	await expect(connectionRows(page).locator('[data-target]').first()).toHaveText('example.com:443');
	await sortBy.selectOption('peak_rate_down');
	await expect(direction).toHaveAccessibleName('Descending');
	expect(await connectionOrder(page)).toEqual(['101', '102', '201', '103']);
	await hover(page, direction);
	await expect(tooltip(page)).toHaveText('Descending');
	await direction.click();
	await expect(direction).toHaveAccessibleName('Ascending');
	await expect(tooltip(page)).toHaveText('Ascending');
	expect(await connectionOrder(page)).toEqual(['103', '201', '102', '101']);
	await sortBy.selectOption('last_up');
	expect(await connectionOrder(page)).toEqual(['103', '201', '102', '101']);
	await sortBy.selectOption('rate_up');
	expect(await connectionOrder(page)).toEqual(['103', '102', '101', '201']);
	await direction.click();
	expect(await connectionOrder(page)).toEqual(['201', '101', '102', '103']);
	await sortBy.selectOption('started');
	expect(await connectionOrder(page)).toEqual(['103', '102', '101', '201']);
	// The expansion is keyed by connection, so it followed its item through every re-sort.
	await expect(page.locator('#connection-details-101')).toHaveCount(1);

	// A query-only route change (Back) re-selects without remounting or stealing focus: build the
	// entries through in-app links first, since the select itself replaces the current entry.
	await page
		.getByRole('navigation', { name: 'Navigation' })
		.getByRole('link', { name: 'Traffic by Rule' })
		.click();
	// The connections link sits in the collapsed band, outside the toggle's surface.
	await ruleRows(page).nth(0).locator('[data-connections] a').click();
	await expect(page).toHaveURL(/#\/connections\?rule=office$/);
	await expect(select).toHaveValue('office');
	await expect(connectionRows(page)).toHaveCount(3);
	await page
		.getByRole('navigation', { name: 'Navigation' })
		.getByRole('link', { name: 'Connections' })
		.click();
	await expect(page).toHaveURL(/#\/connections$/);
	await expect(connectionRows(page)).toHaveCount(4);
	await select.evaluate((element) => ((element as HTMLElement).dataset.marker = 'kept'));
	await search.focus();
	await page.goBack();
	await expect(page).toHaveURL(/#\/connections\?rule=office$/);
	await expect(select).toHaveValue('office');
	await expect(connectionRows(page)).toHaveCount(3);
	await expect(search).toBeFocused();
	await expect(select).toHaveAttribute('data-marker', 'kept');
});

test('disconnect DELETEs that id only, the row leaves on the next poll and its tooltip with it', async ({
	page,
	api,
	failures
}) => {
	await page.goto('/#/connections');
	await expect(connectionRows(page)).toHaveCount(4);
	const chrome = connectionRows(page).nth(1);
	await expect(chrome).toHaveAttribute('data-connection', '102');
	const disconnect = chrome.getByRole('button', { name: 'Disconnect' });
	await hover(page, disconnect);
	await expect(tooltip(page)).toHaveText('Disconnect');
	await disconnect.click();
	await expect(connectionRows(page)).toHaveCount(3);
	expect(await connectionOrder(page)).toEqual(['103', '101', '201']);
	expect(writes(api)).toEqual(['DELETE /apis/stats/connections/102']);
	await expect(page.getByRole('status').filter({ hasText: 'Connection closed.' })).toBeVisible();
	// The hovered row is gone; Chrome may re-hover whatever slid under the pointer, so the
	// tooltip is either hidden or that of the live Disconnect button of another row under it.
	await expect(page.locator('[data-connection="102"]')).toHaveCount(0);
	const hovered = connectionRows(page).locator('button[aria-label="Disconnect"]:hover');
	if ((await hovered.count()) === 1) {
		await expect(hovered).toBeVisible();
		await expect(tooltip(page)).toHaveText('Disconnect');
	} else {
		await expect(tooltip(page)).toHaveCount(0);
	}
	await expect(
		connectionRows(page).nth(0).getByRole('button', { name: 'Disconnect' })
	).toBeEnabled();

	failures.allow = expected400;
	api.fail.set('DELETE /apis/stats/connections/103', 'connection 103 not found');
	await connectionRows(page).nth(0).getByRole('button', { name: 'Disconnect' }).click();
	await expect(
		page.getByRole('alert').filter({ hasText: 'connection 103 not found' })
	).toBeVisible();
	await expect(connectionRows(page)).toHaveCount(3);
	await expect(
		connectionRows(page).nth(0).getByRole('button', { name: 'Disconnect' })
	).toBeEnabled();
});

test('a focused row control keeps focus and its card when a poll moves its row; a removed row gives focus up', async ({
	page,
	api
}) => {
	await page.goto('/#/connections');
	await expect(connectionRows(page)).toHaveCount(4);
	// Ascending download total, chosen through the toolbar.
	await page.getByRole('combobox', { name: 'Sort by' }).selectOption('down');
	await page.getByRole('button', { name: 'Descending' }).click();
	const order = () => connectionOrder(page);
	expect(await order()).toEqual(['103', '102', '101', '201']);
	const path = page.locator('[data-connection="102"]').getByRole('button', { name: 'Path' });
	await path.focus();
	await expect(path).toBeFocused();
	const pathText =
		'this machine → ssh://bastion-2.example:22 (reused) → Hop 1 (reused) → cdn.example.net:443';
	const pathCard = page.locator('#inspect[data-inspect="path"]');
	await expect(pathCard.locator('[data-inspect-path]')).toHaveText(pathText);
	await path.evaluate((element) => ((element as HTMLElement).dataset.marker = 'kept'));

	// Its download total grows past every other row: the next poll moves the row to the end.
	api.snapshot.rules![0].connections![1].stats.down = 3_000_000;
	await expect.poll(order).toEqual(['103', '101', '201', '102']);
	await expect(path).toBeFocused();
	await expect(path).toHaveAttribute('data-marker', 'kept');
	await expect(pathCard.locator('[data-inspect-path]')).toHaveText(pathText);
	// The card followed the button to its new row (below it, or above near the bottom) instead
	// of floating over the old one.
	await expect
		.poll(() =>
			page.evaluate(() => {
				const button = document.activeElement!.getBoundingClientRect();
				const card = document.getElementById('inspect')!.getBoundingClientRect();
				return card.top >= button.bottom ? card.top - button.bottom : button.top - card.bottom;
			})
		)
		.toBeLessThan(12);

	// The connection closes: focus is not sent back to the detached button, nothing is thrown.
	api.snapshot.rules![0].connections!.splice(1, 1);
	await expect(page.locator('[data-connection="102"]')).toHaveCount(0);
	expect(await page.evaluate(() => document.activeElement === document.body)).toBe(true);
	await expect(pathCard).toHaveCount(0);

	// Filtering the focused row away is what the user asked for.
	await connectionRows(page).first().getByRole('button', { name: 'Disconnect' }).focus();
	await page.getByRole('combobox', { name: 'Rule' }).selectOption('mirror');
	await expect(connectionRows(page)).toHaveCount(1);
	expect(
		await page.evaluate(() => document.activeElement?.closest('[data-connection]') === null)
	).toBe(true);
});

test('250 connections render as 200 rows with a note and a Show more button; the count still says 251 and the click reveals the rest at every width', async ({
	page,
	api
}) => {
	const template = snapshotFixture.rules![0].connections![0];
	api.snapshot.rules![0].connections = Array.from({ length: 250 }, (_, index) => ({
		...structuredClone(template),
		id: 1_000 + index,
		client: `10.0.0.${index % 250}:${20_000 + index}`,
		started: new Date(Date.now() - (250 - index) * 1_000).toISOString()
	}));
	const shots = process.env.JW_SHOTS ? '/tmp/jw-polish-s3-shots/' : '';
	const shoot = async (name: string) => {
		if (shots) await page.screenshot({ path: shots + name + '.png', animations: 'disabled' });
	};
	const more = page.locator('[data-connections-more]');
	const show = more.getByRole('button', { name: 'Show 51 more' });
	await page.goto('/#/connections');
	await expect(connectionRows(page)).toHaveCount(200);
	await expect(connectionRows(page).first()).toHaveAttribute('data-connection', '1249');
	await expect(page.locator('[data-connection-count]')).toHaveText('251 connections');
	await expect(more).toHaveText('Showing 200 of 251 Show 51 more');
	await expectNoDocumentOverflow(page, 'connections-250');
	await expectConnectionsFit(page, 'connections-250');
	await expectColumnsAligned(page, 'connections-250');
	// The same 200 keyed items at a tablet width.
	await page.setViewportSize({ width: 820, height: 1180 });
	await expect(connectionRows(page)).toHaveCount(200);
	await expect(connectionRows(page).first()).toHaveAttribute('data-connection', '1249');
	await expectNoDocumentOverflow(page, 'connections-250-tablet');
	await expectColumnsAligned(page, 'connections-250-tablet');
	await page.setViewportSize({ width: 375, height: 812 });
	await show.scrollIntoViewIfNeeded();
	await shoot('connections-375-capped');
	await page.setViewportSize({ width: 1280, height: 800 });
	await show.scrollIntoViewIfNeeded();
	await shoot('connections-1280-capped');

	// The last page follows the click; the button is gone, so focus moves to the first new row.
	await show.focus();
	await show.click();
	await expect(connectionRows(page)).toHaveCount(251);
	await expect(connectionRows(page).nth(200)).toHaveAttribute('data-connection', '1049');
	await expect(more).toHaveCount(0);
	await expect(
		connectionRows(page).nth(200).getByRole('button', { name: 'Expand: example.com:443' })
	).toBeFocused();
	await expect(page.locator('[data-connection-count]')).toHaveText('251 connections');
	await shoot('connections-1280-expanded');
	for (const width of [1280, 820, 375]) {
		await page.setViewportSize({ width, height: 800 });
		await expect(connectionRows(page)).toHaveCount(251);
		await expectNoDocumentOverflow(page, `connections-251-${width}`);
	}
});

test('a pinned card is reached from the keyboard: Enter moves focus into it, Tab walks its links and leaves it where the trigger is', async ({
	page
}) => {
	await page.goto('/#/connections');
	await expect(connectionRows(page)).toHaveCount(4);
	const pid = connectionRows(page).nth(2).locator('[data-process-link] [data-process-pid]');
	const card = page.locator('#inspect[data-inspect="process"]');
	const focusMark = () =>
		page.evaluate(() => {
			const active = document.activeElement as HTMLElement | null;
			if (!active) return '';
			return active.closest('#inspect')
				? 'card:' + (active.getAttribute('href') ?? active.getAttribute('aria-label') ?? active.id)
				: active.outerHTML;
		});

	// Where Tab goes from the trigger when no card holds focus.
	await pid.focus();
	await page.keyboard.press('Tab');
	const after = await focusMark();
	expect(after.startsWith('card:')).toBe(false);

	await pid.focus();
	await page.keyboard.press('Enter');
	await expect(card).toBeVisible();
	await expect(card).toBeFocused();
	const visited: string[] = [];
	for (let step = 0; step < 10 && (await card.count()) > 0; step++) {
		await page.keyboard.press('Tab');
		visited.push(await focusMark());
	}
	expect(visited).toContain('card:#/processes');
	expect(visited.at(-1)).toBe(after);
	await expect(card).toHaveCount(0);

	// Shift+Tab from the card's first stop goes back to the trigger.
	await pid.focus();
	await page.keyboard.press('Enter');
	await expect(card).toBeFocused();
	await page.keyboard.press('Tab');
	await expect(card.getByRole('button', { name: 'Close details' })).toBeFocused();
	await page.keyboard.press('Shift+Tab');
	await expect(pid).toBeFocused();
	await expect(card).toHaveCount(0);
});
