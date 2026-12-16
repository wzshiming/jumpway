import {
	expectColumnsAligned,
	expectConnectionsFit,
	expectHeadersAligned,
	expectHeadersReadable,
	expectMetricsFit,
	expectNoDocumentOverflow
} from './fixtures/statsLayout.ts';
import { connectionRows, FIXED_NOW, hostRows, ruleRows, writes } from './fixtures/statsPage.ts';
import { expect, test } from './fixtures/test.ts';

// Layout of the statistics, hosts and connections items at phone, tablet and desktop widths:
// everything fits, long names wrap and the metric and header columns line up.

test('from 768px up, collapsed rule and host headers keep names and addresses on their lines beside a summary of its own', async ({
	page
}) => {
	await page.clock.setFixedTime(FIXED_NOW);
	// Fixture names fit one line and addresses two (address plus target) at every width.
	const budget = {
		'article[data-rule] a[href^="#/stats?rule="]': 1,
		'[data-address]': 2,
		'[data-host-name]': 1,
		'[data-usage] a': 1
	};
	for (const [route, rows] of [
		['stats', ruleRows],
		['hosts', hostRows]
	] as const) {
		await page.goto(`/#/${route}`);
		await expect(rows(page)).toHaveCount(4);
		// 768 is the sidebar's breakpoint: 224px of sidebar leave the items about 480px.
		for (const width of [768, 820, 1024, 1280]) {
			await page.setViewportSize({ width, height: 800 });
			await expect(page.getByRole('navigation', { name: 'Navigation' })).toBeVisible();
			await expectMetricsFit(page, `${route}-${width}`);
			await expectHeadersReadable(page, `${route}-${width}`, budget);
			await expectNoDocumentOverflow(page, `${route}-${width}`);
			if (width === 820) {
				await page.screenshot({
					path: test.info().outputPath(`tablet-820-${route}.png`),
					animations: 'disabled'
				});
			}
		}
	}
});

test('long rule names wrap inside the usage and endpoint chips at 375px; the chips still link and the row still toggles', async ({
	page,
	api
}) => {
	const long = 'ProductionInternationalHeadquartersTunnel';
	const longer = 'ProductionInternationalHeadquartersTunnelForEngineeringAndDataTeams';
	for (const [from, to] of [
		['office', long],
		['mirror', longer]
	] as const) {
		api.rules.find((rule) => rule.name === from)!.name = to;
		api.status.rules!.find((rule) => rule.name === from)!.name = to;
		api.snapshot.rules!.find((rule) => rule.name === from)!.name = to;
	}
	await page.setViewportSize({ width: 375, height: 812 });
	const bastion = page.locator('article[data-host="bastion.example"]');
	const budget = {
		'[data-host-name]': 1,
		'[data-usage] a': 3,
		'[data-use]': 3,
		'[data-endpoint]': 2
	};
	for (const [lang, expand, uses] of [
		['en', 'Expand: ', [`${long} · Exit chain · Hop 2`, `${longer} · Exit chain · Hop 1`]],
		['zh', '展开: ', [`${long} · 出口链路 · 跳板节点 2`, `${longer} · 出口链路 · 跳板节点 1`]]
	] as const) {
		await page.goto(`/?lang=${lang}#/hosts`);
		await expect(hostRows(page)).toHaveCount(4);
		await expect(bastion.locator('[data-usage] a')).toHaveText([long, longer]);
		await expect(bastion.locator('[data-usage] a').nth(1)).toHaveAttribute(
			'href',
			`#/stats?rule=${longer}`
		);
		await expectMetricsFit(page, `hosts-long-${lang}`);
		await expectHeadersReadable(page, `hosts-long-${lang}`, budget);
		await expectNoDocumentOverflow(page, `hosts-long-${lang}`);
		await bastion.getByRole('button', { name: expand + 'bastion.example' }).click();
		await expect(bastion.locator('[data-use]')).toHaveText(uses);
		await expectMetricsFit(page, `hosts-long-expanded-${lang}`);
		await expectHeadersReadable(page, `hosts-long-expanded-${lang}`, budget);
		await expectNoDocumentOverflow(page, `hosts-long-expanded-${lang}`);
		await bastion.locator('[data-endpoint-row]').first().scrollIntoViewIfNeeded();
		await page.screenshot({
			path: test.info().outputPath(`mobile-375-hosts-long-${lang}.png`),
			animations: 'disabled'
		});
	}

	// The header surface beside the chips still toggles; a wrapped chip still navigates.
	const toggle = bastion.locator('[data-header-toggle]');
	await expect(toggle).toHaveAttribute('aria-expanded', 'true');
	await bastion.locator('[data-host-name]').scrollIntoViewIfNeeded();
	const surface = (await bastion.locator('[data-host-name]').boundingBox())!;
	await page.mouse.click(surface.x + surface.width / 2, surface.y + surface.height / 2);
	await expect(toggle).toHaveAttribute('aria-expanded', 'false');
	await bastion.locator('[data-usage] a').nth(1).click();
	await expect(page).toHaveURL(new RegExp(`#/stats\\?rule=${longer}$`));
	await expect(page.getByRole('button', { name: `收起: ${longer}` })).toBeFocused();
});

test('connections are the same items at every width; an expanded item stays expanded across widths and everything fits', async ({
	page,
	api
}) => {
	await page.clock.setFixedTime(FIXED_NOW);
	await page.goto('/#/connections');
	await expect(connectionRows(page)).toHaveCount(4);
	const budget = {
		'[data-connection] [data-target]': 1,
		'[data-connection] [data-rule-link]': 1,
		'[data-connection] [data-duration]': 1
	};
	for (const width of [768, 820, 1024, 1099, 1100, 1280, 1440]) {
		await page.setViewportSize({ width, height: 900 });
		await expect(page.getByRole('navigation', { name: 'Navigation' })).toBeVisible();
		await expect(page.getByRole('main').locator('table')).toHaveCount(0);
		await expect(connectionRows(page)).toHaveCount(4);
		if (width === 768) {
			await connectionRows(page)
				.nth(2)
				.getByRole('button', { name: 'Expand: example.com:443' })
				.click();
		}
		await expect(page.locator('#connection-details-101')).toBeVisible();
		await expect(
			page
				.locator('[data-connection="101"]')
				.getByRole('button', { name: 'Collapse: example.com:443' })
		).toHaveAttribute('aria-expanded', 'true');
		await expectConnectionsFit(page, `connections-${width}`);
		await expectColumnsAligned(page, `connections-${width}`);
		await expectHeadersReadable(page, `connections-${width}`, budget);
		await expectNoDocumentOverflow(page, `connections-${width}`);
		if (width === 820) {
			await page.screenshot({
				path: test.info().outputPath('tablet-820-connections.png'),
				animations: 'disabled'
			});
		}
	}
	// The item header toggles from its surface too; Disconnect and the rule badge sit above
	// that surface and keep their own actions.
	await page.setViewportSize({ width: 820, height: 900 });
	const card = page.locator('article[data-connection="101"]');
	const surface = (await card.locator('[data-client]').boundingBox())!;
	await page.mouse.click(surface.x + surface.width / 2, surface.y + surface.height / 2);
	await expect(card.locator('[data-header-toggle]')).toHaveAttribute('aria-expanded', 'false');
	await page
		.locator('article[data-connection="103"]')
		.getByRole('button', { name: 'Disconnect' })
		.click();
	await expect(page.locator('[data-connection="103"]')).toHaveCount(0);
	expect(writes(api)).toEqual(['DELETE /apis/stats/connections/103']);
	await expect(card.locator('[data-header-toggle]')).toHaveAttribute('aria-expanded', 'false');
	await card.locator('[data-rule-link]').click();
	await expect(page).toHaveURL(/#\/stats\?rule=office$/);
	await expect(page.getByRole('button', { name: 'Collapse: office' })).toBeFocused();
});

test('the metric columns hold still across items with different numbers, on all three pages, at phone, tablet and desktop widths', async ({
	page,
	api
}) => {
	await page.clock.setFixedTime(FIXED_NOW);
	// Heterogeneous values: a huge total and rate on one connection, zeros on another, dashes on
	// the rule and host without traffic.
	api.snapshot.rules![0].connections![1].stats.down = 987_654_321_000;
	api.snapshot.rules![0].connections![1].stats.rate_down = 123_456_789;
	for (const width of [375, 768, 820, 1280, 1440]) {
		await page.setViewportSize({ width, height: 900 });
		for (const [route, rows] of [
			['stats', ruleRows],
			['hosts', hostRows],
			['connections', connectionRows]
		] as const) {
			await page.goto(`/?w=${width}#/${route}`);
			await expect(rows(page)).toHaveCount(4);
			await expectColumnsAligned(page, `${route}-${width}`);
			await expectMetricsFit(page, `${route}-${width}`);
			await expectNoDocumentOverflow(page, `${route}-${width}`);
		}
		// Four columns from the tablet width on; two column groups on a phone and at 768, where
		// the sidebar and scrollbar leave the band under 29rem.
		const columnsPerRow = await page.evaluate(() => {
			const cells = Array.from(
				document.querySelectorAll<HTMLElement>('article[data-connection] [data-column]')
			).slice(0, 4);
			return new Set(cells.map((cell) => Math.round(cell.getBoundingClientRect().top))).size;
		});
		expect(columnsPerRow, `rows of columns at ${width}`).toBe(width <= 768 ? 2 : 1);
	}
});

test('the header columns hold still too: names, clients, durations and actions of every item share their edges on all three pages, in one row on a desktop and two rows on a tablet', async ({
	page,
	api
}) => {
	await page.clock.setFixedTime(FIXED_NOW);
	// Durations from seconds to days beside clients with and without a process name.
	api.snapshot.rules![1].connections![0].started = '2026-09-14T03:56:00Z';
	for (const width of [375, 768, 820, 1280, 1440]) {
		await page.setViewportSize({ width, height: 900 });
		for (const [route, rows] of [
			['stats', ruleRows],
			['hosts', hostRows],
			['connections', connectionRows]
		] as const) {
			await page.goto(`/?h=${width}#/${route}`);
			await expect(rows(page)).toHaveCount(4);
			await expectHeadersAligned(page, `${route}-${width}`);
			await expectNoDocumentOverflow(page, `${route}-${width}`);
		}
		await expect(page.locator('[data-connection="201"] [data-duration]')).toHaveText('5 d 5 h');
		// Desktop: identity, client, summary and chevron in one row; tablet: the summary takes a
		// second row under identity and client; phone: identity beside the chevron, the rest below.
		const rowsOf = await page.evaluate(() => {
			const item = document.querySelector<HTMLElement>('article[data-connection]')!;
			const box = (hook: string) =>
				item.querySelector(`[data-header-${hook}]`)!.getBoundingClientRect();
			const identity = box('identity');
			const besideIdentity = (hook: string) => {
				const cell = box(hook);
				return cell.top < identity.bottom - 1 && identity.top < cell.bottom - 1;
			};
			return {
				detail: besideIdentity('detail'),
				summary: besideIdentity('summary'),
				toggle: besideIdentity('toggle')
			};
		});
		expect(rowsOf, `header rows at ${width}`).toEqual({
			detail: width > 375,
			summary: width >= 1280,
			toggle: true
		});
		if (width === 1280) {
			for (const route of ['connections', 'stats', 'hosts']) {
				await page.goto(`/?s=${width}#/${route}`);
				await expect(page.locator('article')).toHaveCount(4);
				await page.screenshot({
					path: test.info().outputPath(`${route}-1280-en.png`),
					animations: 'disabled'
				});
			}
		}
	}
});

test('full IPv6 clients fit the items at phone, tablet and desktop widths', async ({
	page,
	api
}) => {
	const client = '2001:db8f:1234:5678:9abc:def0:1234:5678';
	api.snapshot.rules![0].connections![0].client = `[${client}]:52000`;
	for (const width of [375, 768, 820, 1100, 1280]) {
		await page.setViewportSize({ width, height: 900 });
		await page.goto(`/?width=${width}#/connections`);
		await expect(connectionRows(page)).toHaveCount(4);
		await expect(page.locator('[data-connection="101"] [data-client]')).toContainText(client);
		await expectConnectionsFit(page, `connections-ipv6-${width}`);
		await expectNoDocumentOverflow(page, `connections-ipv6-${width}`);
	}
});

test('long targets, IPv6 clients, process names and rule names wrap across mobile and desktop in both languages', async ({
	page,
	api
}) => {
	const long = 'ProductionInternationalHeadquartersTunnelForEngineeringAndDataTeams';
	const target = 'a-very-long-subdomain-name.internal.engineering.example-corporation.com:8443';
	api.rules.find((rule) => rule.name === 'office')!.name = long;
	api.status.rules!.find((rule) => rule.name === 'office')!.name = long;
	const office = api.snapshot.rules!.find((rule) => rule.name === 'office')!;
	office.name = long;
	office.connections![0].target = target;
	office.connections![0].client = '[2001:db8f:1234:5678:9abc:def0:1234:5678]:52000';
	office.connections![0].process = {
		pid: 31337,
		name: 'com.example.SomeVeryLongHelperProcessName (Renderer)'
	};
	const budget = {
		'[data-connection] [data-target]': 4,
		'[data-connection] [data-rule-link]': 4,
		'[data-connection] [data-client]': 4,
		'[data-connection] [data-duration]': 1,
		'[data-connection-facts] dd': 6
	};
	for (const [lang, expand] of [
		['en', 'Expand: '],
		['zh', '\u5c55\u5f00: ']
	] as const) {
		for (const width of [375, 390, 1280]) {
			await page.setViewportSize({ width, height: 900 });
			// A distinct query per width: the same URL would be a same-document navigation.
			await page.goto(`/?lang=${lang}&w=${width}#/connections`);
			await expect(connectionRows(page)).toHaveCount(4);
			const row = page.locator('[data-connection="101"]');
			await expect(row.locator('[data-rule-link]')).toHaveText(long);
			await expect(row.locator('[data-target]')).toHaveText(target);
			await expect(row.locator('[data-client]')).toContainText('SomeVeryLongHelperProcessName');
			await expectConnectionsFit(page, `connections-long-${lang}-${width}`);
			await expectHeadersReadable(page, `connections-long-${lang}-${width}`, budget);
			await expectNoDocumentOverflow(page, `connections-long-${lang}-${width}`);
			await row.getByRole('button', { name: expand + target }).click();
			await expect(page.locator('#connection-details-101')).toBeVisible();
			await expect(page.locator('#connection-details-101 [data-path]')).toContainText(target);
			await expectConnectionsFit(page, `connections-long-expanded-${lang}-${width}`);
			await expectHeadersReadable(page, `connections-long-expanded-${lang}-${width}`, budget);
			await expectNoDocumentOverflow(page, `connections-long-expanded-${lang}-${width}`);
			if (width === 375 && lang === 'zh') {
				await row.scrollIntoViewIfNeeded();
				await page.screenshot({
					path: test.info().outputPath('mobile-375-connections-long-zh.png'),
					animations: 'disabled'
				});
			}
		}
	}
	// The rule select stays compact while holding the full name; the detail carries the rule
	// through its statistics link.
	const select = page.locator('#connections-rule');
	await select.selectOption(long);
	await expect(page).toHaveURL(new RegExp(`#/connections\\?rule=${long}$`));
	await expect(connectionRows(page)).toHaveCount(3);
	expect(
		await select.evaluate((element) => element.getBoundingClientRect().width)
	).toBeLessThanOrEqual(14 * 16 + 1);
	await expectNoDocumentOverflow(page, 'connections-long-selected');
});
