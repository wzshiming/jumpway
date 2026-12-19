import type { Locator, Page } from '@playwright/test';
import {
	routedRulesFixture,
	routedStatsFixture,
	routingFixture,
	rulesFixture
} from './fixtures/api.ts';
import {
	cards,
	exitHops,
	exitPanel,
	heading,
	hopUrls,
	LEGACY,
	unsaved,
	wayMap
} from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';

// The routes that fork the exit chain of a proxy rule in the rule editor, in real Chrome against
// the stateful mock. The chain is a tree, and is drawn as one: a map with a line a way, the hops of
// the rule first and under each way that forks a line a route, with what it matches, the hops it
// goes on through and where it ends, the connections no route matches last. What is picked on
// the map, a hop, a route or that rest, is edited beside it, one at a time: the conditions of a
// route and how what matches goes on, through hops of its own, out where the fork is, directly or
// nowhere. A plus on a line adds there: a hop, or a fork.

// The rows of the map: every route, those after the ways of others too, and one by its number.
const rows = (page: Page) => wayMap(page).locator('[data-route]');
const row = (page: Page, number: string) => wayMap(page).locator(`[data-route="${number}"]`);
// The line of a row itself, without those of the routes after its way.
const lineOf = (entry: Locator) => entry.locator('> .way-line');
// What picks a route on the map: its number and what it matches.
const head = (page: Page, number: string) => lineOf(row(page, number)).locator('[data-route-head]');
// The branch of the connections no route matches, of the fork of the rule or of that after the way
// of the route numbered: the last of its fork, and no route to take out. Where it goes on through
// hops and forks again, it is the row of those hops, and the rows of that fork follow it.
const rest = (page: Page, fork = '') =>
	wayMap(page).locator(`[data-route-rest][data-fork="${fork}"]`);
// The fork each row of the map is of, read down: the number of the way that forks, none the rule's.
const forksOf = (page: Page) =>
	wayMap(page)
		.locator('.way-line:not([data-way-line="listen"])')
		.evaluateAll((lines) => lines.map((line) => line.parentElement!.getAttribute('data-fork')));
const restHead = (page: Page, fork = '') => lineOf(rest(page, fork)).locator('[data-rest-head]');
// The hops a row goes on through.
const hopsOf = (entry: Locator) => lineOf(entry).locator('[data-hop]');
// A place on a line: its plus adds a hop there, and the fork beside the plus forks the way there.
const plus = (line: Locator, name: string) => line.getByRole('button', { name, exact: true });
// Where routes are added among the rows of a fork: before each of them, and before what is left.
const adders = (page: Page, fork = '') =>
	wayMap(page).locator(`[data-route-add][data-fork="${fork}"] > button`);
const named = (buttons: Locator) =>
	buttons.evaluateAll((all) => all.map((button) => button.getAttribute('aria-label')));
// The trunk: the line of the way of the rule itself.
const trunk = (page: Page) => wayMap(page).locator('> [data-way-line="exit"]');
// What the pluses of a line add after, in their order.
const places = (line: Locator) =>
	line
		.locator('[data-gap] > [data-gap-hop]')
		.evaluateAll((buttons) => buttons.map((button) => button.getAttribute('aria-label')));
// The ways of the map as they read from this machine on, the trunk first, without what only a
// screen reader is told.
const mapLines = (page: Page) => linesOf(wayMap(page));
// Those of any map: that of the editor, or the one a card draws, which is only read.
const linesOf = (map: Locator) =>
	map.locator('.way-line:not([data-way-line="listen"])').evaluateAll((lines) =>
		lines.map((line) => {
			const copy = line.cloneNode(true) as HTMLElement;
			copy.querySelectorAll('.sr-only').forEach((node) => node.remove());
			return copy.textContent!.replace(/\s+/g, ' ').trim();
		})
	);
// What is edited beside the map: of the route that is picked, its conditions and how it goes on.
const title = (page: Page) => exitPanel(page).getByRole('heading');
const kind = (page: Page, number: number) =>
	exitPanel(page).getByRole('combobox', { name: `Condition ${number}`, exact: true });
const values = (page: Page, number: number) =>
	exitPanel(page).getByRole('textbox', { name: `Values of condition ${number}`, exact: true });
const choices = (page: Page, number: number) =>
	exitPanel(page).getByRole('group', { name: `Values of condition ${number}`, exact: true });
// How what a branch matches goes on: every way on side by side, one of them chosen.
const then = (page: Page) => exitPanel(page).getByRole('group', { name: 'Then', exact: true });
const go = (page: Page, name: string) =>
	then(page).getByRole('radio', { name, exact: true }).check();
// The hops a branch goes on through, as the panel lists them to pick from.
const listed = (page: Page) => exitPanel(page).locator('[data-panel-hops] .way-node');
// What the route that is edited shows: each condition as its kind and values, and how it goes on.
const shown = (page: Page) =>
	exitPanel(page).evaluate((element) => ({
		when: Array.from(element.querySelectorAll<HTMLElement>('[data-condition]')).map((condition) => {
			const typed = condition.querySelector<HTMLInputElement>('input[type="text"]');
			const picked = Array.from(condition.querySelectorAll('[data-picked]')).map((chip) =>
				chip.getAttribute('data-picked')!
			);
			const checked = Array.from(
				condition.querySelectorAll<HTMLInputElement>('input[type="checkbox"]:checked')
			).map((box) => box.closest('label')!.textContent!.trim());
			return [
				condition.getAttribute('data-condition'),
				typed ? typed.value : [...picked, ...checked].join(', ')
			];
		}),
		then: element
			.querySelector<HTMLInputElement>('input[type="radio"]:checked')!
			.closest('label')!
			.textContent!.trim()
	}));
// Forks a line at one of its pluses: the new route is the one edited then.
async function forkAt(_page: Page, line: Locator, place: string) {
	await plus(line, place.replace(/^Add/, 'Fork')).click();
}

// The proxy rules besides that edited can be handed the connections: the last way on.
const TARGETS = ['More hops', 'Leave here', 'Direct', 'Reject', 'Another rule'];

test.beforeEach(({ api }) => {
	api.rules = structuredClone([...rulesFixture, ...routedRulesFixture]);
});

test('the exit chain is drawn as the tree it is, each route picked on it and edited beside it, and an edit of them is saved in their order', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/home');
	await expect(heading(page)).toHaveText('home');
	const panel = exitPanel(page);
	// One line a way: the hops of the rule, then under the fork a line a route, each to where it
	// ends, those after the way of a route under it, and the connections none matches last.
	expect(await mapLines(page)).toEqual([
		'hop-a.example socks5',
		'1 Domain ads.example, *.tracker.example reject',
		'2 Country (GeoIP) cn, private direct Target',
		'3 List gfw Network tcp tokyo.example http',
		'3.1 Destination port 22 osaka.example ssh Target',
		'Everything else Target',
		'Everything else Target'
	]);
	await expect(rows(page)).toHaveCount(4);
	await expect(row(page, '3').locator('[data-routes="3"] > [data-route]')).toHaveAttribute(
		'data-route',
		'3.1'
	);
	// Nothing is edited on the map. What is edited is beside it, one thing at a time: to begin
	// with the hop this machine dials.
	await expect(wayMap(page).locator('input, select')).toHaveCount(0);
	await expect(exitHops(page)).toHaveAttribute('aria-current', 'true');
	await expect(title(page)).toHaveText('Hop 1 · exit node · dialed from this machine');
	await expect(hopUrls(page)).toHaveValue('socks5://demo:placeholder@hop-a.example:1080');

	// A route is picked on the map: its conditions, and how what matches goes on, every way on in
	// sight with what the chosen one does under them.
	await head(page, '1').click();
	await expect(panel).toBeFocused();
	await expect(head(page, '1')).toHaveAttribute('aria-current', 'true');
	await expect(exitHops(page)).not.toHaveAttribute('aria-current');
	await expect(title(page)).toHaveText('Route 1');
	expect(await shown(page)).toEqual({
		when: [['domain', 'ads.example, *.tracker.example']],
		then: 'Reject'
	});
	await expect(then(page).locator('label')).toHaveText(TARGETS);
	await expect(then(page)).toContainText('The matching connections are refused.');
	await head(page, '2').click();
	await expect(title(page)).toHaveText('Route 2');
	expect(await shown(page)).toEqual({ when: [['geoip', 'cn, private']], then: 'Direct' });
	// The third goes on through a hop of its own, which is picked as any hop: on the map, or
	// where the route lists it.
	await head(page, '3').click();
	expect(await shown(page)).toEqual({
		when: [
			['list', 'gfw'],
			['network', 'tcp']
		],
		then: 'More hops'
	});
	await expect(listed(page)).toHaveText([/tokyo\.example\s*http/]);
	await listed(page).click();
	await expect(hopsOf(row(page, '3'))).toHaveAttribute('aria-current', 'true');
	await expect(title(page)).toHaveText(
		'Hop 1 · exit node · reached through the hops before the fork'
	);
	await expect(panel.locator('[data-hop-note]')).toHaveText('On the way of route 3');
	await expect(hopUrls(page)).toHaveValue('http://tokyo.example:8080');
	// Its way forks again after that hop: the routes there are picked the same way.
	await head(page, '3.1').click();
	await expect(title(page)).toHaveText('Route 3.1');
	expect(await shown(page)).toEqual({ when: [['port', '22']], then: 'More hops' });
	await hopsOf(row(page, '3.1')).click();
	await expect(hopUrls(page)).toHaveValue('ssh://ops@osaka.example:22');
	// What no route matches is a branch of the fork as the others, the last: it leaves where the
	// fork is, and is no route to take out.
	await restHead(page).click();
	await expect(restHead(page)).toHaveAttribute('aria-current', 'true');
	await expect(title(page)).toHaveText('Everything else');
	await expect(then(page).getByRole('radio', { name: 'Leave here' })).toBeChecked();
	await expect(then(page)).toContainText('They leave here, after the hops before the fork.');
	await expect(panel.getByRole('button', { name: 'Delete route' })).toHaveCount(0);
	// A branch is picked by where it ends too, to say how it goes on.
	await lineOf(row(page, '1')).locator('[data-way-end]').click();
	await expect(title(page)).toHaveText('Route 1');
	await expect(then(page).getByRole('radio', { name: 'Reject' })).toBeFocused();
	await expect(unsaved(page)).toHaveCount(0);

	// The second route also matches by port, and the map says so as it is typed.
	await head(page, '2').click();
	await panel.getByRole('button', { name: 'Add condition' }).click();
	await expect(kind(page, 2)).toBeFocused();
	// A kind names its values once in a route: those it matches by already are not offered again.
	expect(await kind(page, 2).locator('option').allTextContents()).toEqual([
		'Domain',
		'List',
		'Destination IP',
		'ASN',
		'Protocol',
		'Network',
		'Destination port',
		'Source address',
		'Process'
	]);
	await kind(page, 2).selectOption('port');
	await expect(values(page, 2)).toHaveAttribute('placeholder', '443, 8000-8999');
	await values(page, 2).fill('443 8000-8999');
	await expect(head(page, '2')).toContainText('Destination port 443, 8000-8999');
	// The third moves before it with its way, and is still the one edited.
	await head(page, '3').click();
	await expect(panel.getByRole('button', { name: 'Down' })).toBeDisabled();
	await panel.getByRole('button', { name: 'Up', exact: true }).click();
	await expect(title(page)).toHaveText('Route 2');
	await expect(head(page, '2')).toHaveAttribute('aria-current', 'true');
	await expect(head(page, '2')).toContainText('List gfw');
	await expect(row(page, '2.1')).toHaveCount(1);
	// The first is gone: the one after it is edited then, and also takes UDP.
	await head(page, '1').click();
	await panel.getByRole('button', { name: 'Delete route' }).click();
	await expect(rows(page)).toHaveCount(3);
	await expect(panel).toBeFocused();
	await expect(title(page)).toHaveText('Route 1');
	await choices(page, 2).getByLabel('udp').check();
	expect(await mapLines(page)).toEqual([
		'hop-a.example socks5',
		'1 List gfw Network tcp, udp tokyo.example http',
		'1.1 Destination port 22 osaka.example ssh Target',
		'Everything else Target',
		'2 Country (GeoIP) cn, private Destination port 443, 8000-8999 direct Target',
		'Everything else Target'
	]);
	await expect(unsaved(page)).toBeVisible();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.writes).toEqual([
		{
			method: 'PUT',
			path: '/apis/configs/rules/home',
			body: {
				name: 'home',
				listen: { host: '127.0.0.1', port: 18300, protocols: LEGACY },
				forward: {
					way: [{ lb: ['socks5://demo:placeholder@hop-a.example:1080'] }],
					routes: [
						{
							match: { list: ['gfw'], network: ['tcp', 'udp'] },
							way: [{ lb: ['http://tokyo.example:8080'] }],
							routes: [{ match: { port: ['22'] }, way: [{ lb: ['ssh://ops@osaka.example:22'] }] }]
						},
						{
							match: { geoip: ['cn', 'private'], port: ['443', '8000-8999'] },
							action: 'direct'
						}
					]
				}
			}
		}
	]);
});

test('a route is added by a plus on the line, selecting the lists of the configuration, typed conditions besides, and goes on through hops of its own, which fork again', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/office');
	await expect(heading(page)).toHaveText('office');
	const panel = exitPanel(page);
	// No route forks the chain yet, so there is no fork to show: the map is one line, with a plus
	// after each place of it, this machine and every hop.
	expect(await mapLines(page)).toEqual(['bastion.example ssh +1 hop-a.example socks5 Target']);
	expect(await places(trunk(page))).toEqual([
		'Add after this machine',
		'Add after hop 2',
		'Add after hop 1'
	]);
	// After the last hop the way forks. The new route is the one edited, and the rule selects the
	// lists, chosen rather than typed: with lists in the configuration, that is what it starts from.
	await forkAt(page, trunk(page), 'Add after hop 1');
	expect(await mapLines(page)).toEqual([
		'bastion.example ssh +1 hop-a.example socks5',
		'1 List … not filled in Target',
		'Everything else Target'
	]);
	await expect(head(page, '1')).toHaveAttribute('aria-current', 'true');
	await expect(title(page)).toHaveText('Route 1');
	await expect(kind(page, 1)).toBeFocused();
	await expect(kind(page, 1)).toHaveValue('list');
	expect(await choices(page, 1).getByRole('checkbox').count()).toBe(2);
	await expect(choices(page, 1).getByRole('link', { name: 'Manage lists' })).toHaveAttribute(
		'href',
		'#/lists'
	);
	// It goes on through a hop of its own, there to fill in: what a route goes on through is in
	// sight from the start, on the map and where the route lists it.
	expect((await shown(page)).then).toBe('More hops');
	await expect(then(page)).toContainText(
		'The matching connections go on through hops of their own, and can fork again after them.'
	);
	await expect(listed(page)).toHaveText([/not filled in/]);

	// A condition needs a value: the save marks it, on the map too, and shows it.
	await page.keyboard.press('ControlOrMeta+s');
	await expect(kind(page, 1)).toHaveAccessibleDescription(
		'Give at least one value, or remove the condition.'
	);
	await expect(kind(page, 1)).toBeFocused();
	await expect(head(page, '1')).toHaveAttribute('data-invalid');
	expect(api.writes).toEqual([]);
	await choices(page, 1).getByLabel('mine').check();
	await expect(kind(page, 1)).not.toHaveAttribute('aria-invalid', 'true');
	await expect(head(page, '1')).not.toHaveAttribute('data-invalid');
	await expect(head(page, '1')).toContainText('List mine');

	// The kinds whose values are typed narrow it.
	await panel.getByRole('button', { name: 'Add condition' }).click();
	await expect(kind(page, 2)).toHaveValue('domain');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(values(page, 2)).toHaveAccessibleDescription(
		'Give at least one value, or remove the condition.'
	);
	await expect(values(page, 2)).toBeFocused();
	expect(api.writes).toEqual([]);
	await values(page, 2).fill('example.com, *.example.org');
	await expect(values(page, 2)).not.toHaveAttribute('aria-invalid', 'true');

	// It goes on through more hops, leaves where the fork is, connects directly or goes nowhere:
	// there is no other rule to go through, the way itself is what forks. The line follows.
	await expect(then(page).locator('label')).toHaveText(TARGETS);
	await go(page, 'Direct');
	await expect(listed(page)).toHaveCount(0);
	await expect(hopsOf(row(page, '1'))).toHaveCount(0);
	await expect(lineOf(row(page, '1')).locator('[data-way-end]')).toHaveText(/direct\s*Target/);
	await expect(then(page)).toContainText(
		'The matching connections are made directly from this machine, through no hop.'
	);
	// Back on its way the hop is still there. It is picked to be edited, and without it the
	// route is what is edited again.
	await go(page, 'More hops');
	await expect(hopsOf(row(page, '1'))).toHaveCount(1);
	await hopsOf(row(page, '1')).click();
	await expect(title(page)).toHaveText(
		'Hop 1 · exit node · reached through the hops before the fork'
	);
	await panel.getByRole('button', { name: 'Delete hop' }).click();
	await expect(title(page)).toHaveText('Route 1');
	await expect(hopsOf(row(page, '1'))).toHaveCount(0);
	// Without a hop, going on starts with one to fill in; the route lists it, and adds more.
	await go(page, 'Leave here');
	await go(page, 'More hops');
	await expect(hopsOf(row(page, '1'))).toHaveCount(1);
	await expect(listed(page)).toHaveCount(1);
	// A hop left blank is marked, and is the one edited then.
	await page.keyboard.press('ControlOrMeta+s');
	await expect(hopsOf(row(page, '1'))).toHaveAttribute('aria-current', 'true');
	await expect(hopsOf(row(page, '1'))).toHaveAttribute('data-invalid');
	await expect(hopUrls(page)).toBeFocused();
	await expect(hopUrls(page)).toHaveAccessibleDescription('Enter a proxy URL.');
	expect(api.writes).toEqual([]);
	await hopUrls(page).fill('http://tokyo.example:8080');
	await expect(hopsOf(row(page, '1'))).toHaveText(/tokyo\.example\s*http/);

	// After that hop the way forks again: what its route matches is refused there.
	expect(await places(lineOf(row(page, '1')))).toEqual([
		'Add at the start of route 1',
		'Add after hop 1'
	]);
	await forkAt(page, lineOf(row(page, '1')), 'Add after hop 1');
	await expect(title(page)).toHaveText('Route 1.1');
	await kind(page, 1).selectOption('protocol');
	await choices(page, 1).getByLabel('quic').check();
	await go(page, 'Reject');

	// A route keeps a condition, which is what tells it from the rest: the last is not taken out.
	await expect(panel.getByRole('button', { name: 'Remove condition' })).toBeDisabled();
	await head(page, '1').click();
	await expect(panel.getByRole('button', { name: 'Remove condition' }).first()).toBeEnabled();
	// What no route matches leaves where the fork is until it is said to go on another way.
	await restHead(page).click();
	await expect(then(page).locator('label')).toHaveText(TARGETS);
	await expect(then(page).getByRole('radio', { name: 'Leave here' })).toBeChecked();
	await go(page, 'Reject');
	await expect(then(page)).toContainText('They are refused.');
	await expect(restHead(page)).toHaveAttribute('aria-current', 'true');
	expect(await mapLines(page)).toEqual([
		'bastion.example ssh +1 hop-a.example socks5',
		'1 List mine Domain example.com, *.example.org tokyo.example http',
		'1.1 Protocol quic reject',
		'Everything else Target',
		'2 Everything else reject'
	]);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.rules.find((rule) => rule.name === 'office')?.forward.routes).toEqual([
		{
			match: { domain: ['example.com', '*.example.org'], list: ['mine'] },
			way: [{ lb: ['http://tokyo.example:8080'] }],
			routes: [{ match: { protocol: ['quic'] }, action: 'reject' }]
		},
		{ action: 'reject' }
	]);
});

test('the chain forks after any place of it: the hops from there on go on as the way of the rest, and come back when the fork is taken out', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/office');
	await expect(heading(page)).toHaveText('office');
	const panel = exitPanel(page);
	const hops = exitHops(page);
	// The hops read left to right as connections pass them, from this machine on, and after each
	// place of the line a plus adds: a hop, or a fork.
	await expect(hops.nth(0)).toContainText('Hop 2 · dialed from this machine');
	await expect(hops.nth(1)).toContainText('Hop 1 · exit node');
	expect(await places(trunk(page))).toEqual([
		'Add after this machine',
		'Add after hop 2',
		'Add after hop 1'
	]);
	await expect(rows(page)).toHaveCount(0);

	// After the hop this machine dials: that hop stays, and the exit node goes on after the fork,
	// as the way of the rest, behind a new route to fill in.
	await forkAt(page, trunk(page), 'Add after hop 2');
	expect(await mapLines(page)).toEqual([
		'bastion.example ssh +1',
		'1 List … not filled in Target',
		'2 Everything else hop-a.example socks5 Target'
	]);
	await expect(hops).toHaveCount(1);
	await expect(hops).toContainText('Hop 1 · exit node · dialed from this machine');
	await expect(kind(page, 1)).toBeFocused();
	// The hop that was filled in is in a branch that is no route to take out.
	await restHead(page).click();
	await expect(then(page).getByRole('radio', { name: 'More hops' })).toBeChecked();
	await expect(listed(page)).toHaveText([/hop-a\.example\s*socks5/]);
	await expect(panel.getByRole('button', { name: 'Delete route' })).toHaveCount(0);
	await hopsOf(rest(page)).click();
	await expect(panel.locator('[data-hop-note]')).toHaveText('On the way of everything else');
	await expect(hopUrls(page)).toHaveValue('socks5://demo:placeholder@hop-a.example:1080');
	// Taking the new route out again leaves the chain as it was: the exit node is a hop of it
	// again, the fork is gone, and nothing is unsaved. What is edited is where the way begins.
	await head(page, '1').click();
	await panel.getByRole('button', { name: 'Delete route' }).click();
	expect(await mapLines(page)).toEqual(['bastion.example ssh +1 hop-a.example socks5 Target']);
	await expect(rows(page)).toHaveCount(0);
	await expect(hops.nth(0)).toHaveAttribute('aria-current', 'true');
	await expect(unsaved(page)).toHaveCount(0);

	// Forked there again, the way of the rest takes a hop after its own, and forks between them.
	await forkAt(page, trunk(page), 'Add after hop 2');
	await expect(kind(page, 1)).toBeFocused();
	const onward = lineOf(rest(page));
	expect(await places(onward)).toEqual(['Add at the start of everything else', 'Add after hop 1']);
	await plus(onward, 'Add after hop 1').click();
	await expect(hopsOf(rest(page))).toHaveCount(2);
	await expect(hopsOf(rest(page)).nth(1)).toHaveAttribute('aria-current', 'true');
	await expect(title(page)).toHaveText('Hop 1 · exit node');
	await hopUrls(page).fill('http://tokyo.example:8080');
	await expect(hopsOf(rest(page)).nth(0)).toContainText(
		'Hop 2 · reached through the hops before the fork'
	);
	await forkAt(page, onward, 'Add after hop 2');
	await expect(rows(page)).toHaveCount(2);
	await expect(title(page)).toHaveText('Route 2.1');
	await expect(kind(page, 1)).toBeFocused();
	// What no route of the rule matches goes on through the hop before that fork: a row that says
	// so, and the rows of the fork after it a level in, under it.
	await expect(rest(page)).toHaveAttribute('data-route-through', '');
	await expect(restHead(page)).toHaveText(/Everything else\s*2\s*Then through/);
	await expect(hopsOf(rest(page))).toHaveText([/hop-a\.example\s*socks5/]);
	await expect(rest(page, '2')).toHaveAttribute('data-route-rest', '2.2');
	await expect(hopsOf(rest(page, '2'))).toHaveText([/tokyo\.example\s*http/]);
	await expect(rest(page).locator('> [data-routes="2"]')).toHaveCount(1);

	// What the lists select leaves directly at the first fork, and SSH where the second is.
	await head(page, '1').click();
	await choices(page, 1).getByLabel('mine').check();
	await go(page, 'Direct');
	await head(page, '2.1').click();
	await kind(page, 1).selectOption('port');
	await values(page, 1).fill('22');
	await go(page, 'Leave here');
	expect(await mapLines(page)).toEqual([
		'bastion.example ssh +1',
		'1 List mine direct Target',
		'2 Then through hop-a.example socks5',
		'2.1 Destination port 22 Target',
		'2.2 Everything else tokyo.example http Target'
	]);
	expect(await forksOf(page)).toEqual([null, '', '', '2', '2']);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.rules.find((rule) => rule.name === 'office')?.forward).toEqual({
		way: [{ lb: ['ssh://ops@bastion.example:22', 'ssh://ops@bastion-2.example:22'] }],
		routes: [
			{ match: { list: ['mine'] }, action: 'direct' },
			{
				way: [{ lb: ['socks5://demo:placeholder@hop-a.example:1080'] }],
				routes: [{ match: { port: ['22'] } }, { way: [{ lb: ['http://tokyo.example:8080'] }] }]
			}
		]
	});
});

test('what no route matches goes on: where it goes on through hops and forks again, the rows of that fork are a level in under it, as those of the fork of any route', async ({
	page,
	api
}) => {
	// What no route of the rule matches goes on through Tokyo and forks there, and what nothing
	// matches there forks once more, where it is.
	api.rules = [
		...api.rules,
		{
			name: 'deep',
			listen: { host: '127.0.0.1', port: 18310 },
			forward: {
				way: ['socks5://demo:placeholder@hop-a.example:1080'],
				routes: [
					{ match: { geoip: ['cn'] }, action: 'direct' },
					{
						way: ['http://tokyo.example:8080'],
						routes: [
							{ match: { port: ['22'] }, way: ['ssh://ops@osaka.example:22'] },
							{ routes: [{ match: { network: 'udp' }, action: 'reject' }] }
						]
					}
				]
			}
		}
	];
	await page.goto('/#/rules/deep');
	await expect(heading(page)).toHaveText('deep');
	const panel = exitPanel(page);
	// Read down, the rows are in the order connections are tried against them.
	const drawn = [
		'hop-a.example socks5',
		'1 Country (GeoIP) cn direct Target',
		'2 Then through tokyo.example http',
		'2.1 Destination port 22 osaka.example ssh Target',
		'2.2 Then',
		'2.2.1 Network udp reject',
		'Everything else Target'
	];
	expect(await mapLines(page)).toEqual(drawn);
	expect(await forksOf(page)).toEqual([null, '', '', '2', '2', '2.2', '2.2']);
	// Each fork is a level in under the row it forks.
	await expect(rest(page).locator('> [data-routes="2"]')).toHaveCount(1);
	await expect(rest(page, '2').locator('> [data-routes="2.2"]')).toHaveCount(1);
	// The row of what goes on is the rest of its fork all the same: picked, it is edited as that.
	await expect(rest(page)).toHaveAttribute('data-route-through', '');
	await restHead(page).click();
	await expect(restHead(page)).toHaveAttribute('aria-current', 'true');
	await expect(then(page).getByRole('radio', { name: 'More hops' })).toBeChecked();
	await expect(listed(page)).toHaveText([/tokyo\.example\s*http/]);
	await expect(panel.getByRole('button', { name: 'Delete route' })).toHaveCount(0);
	await restHead(page, '2').click();
	await expect(restHead(page)).not.toHaveAttribute('aria-current', 'true');
	await expect(restHead(page, '2')).toHaveAttribute('aria-current', 'true');
	await expect(listed(page)).toHaveCount(0);
	// Every fork takes a route where its rows are, before what goes on.
	expect(await named(adders(page))).toEqual([
		'Add a route before route 1',
		'Add a route before everything else'
	]);
	expect(await named(adders(page, '2'))).toEqual([
		'Add a route before route 2.1',
		'Add a route before everything else'
	]);
	await expect(adders(page, '2.2')).toHaveCount(2);
	// Where the hops of what goes on begin, a fork would be one more route of the fork before
	// them: the place before that row adds it, and the line itself offers the fork after its hop.
	const through = lineOf(rest(page));
	expect(await places(through)).toEqual(['Add at the start of everything else', 'Add after hop 1']);
	expect(await named(through.locator('[data-gap-fork]'))).toEqual([
		'Add a route before everything else',
		'Fork after hop 1'
	]);
	await through.locator('[data-gap-fork]').first().click();
	await expect(title(page)).toHaveText('Route 2');
	await expect(rest(page)).toHaveAttribute('data-route-rest', '3');
	expect((await mapLines(page)).slice(2)).toEqual([
		expect.stringMatching(/^2 /),
		'3 Then through tokyo.example http',
		'3.1 Destination port 22 osaka.example ssh Target',
		'3.2 Then',
		'3.2.1 Network udp reject',
		'Everything else Target'
	]);
	await panel.getByRole('button', { name: 'Delete route' }).click();
	expect(await mapLines(page)).toEqual(drawn);
	await expect(unsaved(page)).toHaveCount(0);

	// The card of the rule draws the same map, with nothing to pick or add.
	await page.goto('/');
	const map = cards(page)
		.filter({ has: page.getByRole('link', { name: 'deep', exact: true }) })
		.locator('[data-way-map]');
	expect(await linesOf(map)).toEqual(drawn);
	await expect(map.locator('[data-route-through]')).toHaveCount(2);
	await expect(
		map.locator('[data-gap], [data-route-add], [data-route-head]:is(button)')
	).toHaveCount(0);
});

test('a way begins with a fork too, at this machine, and the hops of a branch are added where it is edited', async ({
	page,
	api
}) => {
	await page.goto('/#/new');
	const panel = exitPanel(page);
	await page.getByLabel('Rule name', { exact: true }).fill('split');
	await page.getByLabel('Port', { exact: true }).fill('18555');
	// Nothing on the way yet: this machine connects directly, and what the way can begin with is
	// offered where it would be edited, a hop or a fork.
	expect(await mapLines(page)).toEqual(['Target']);
	await expect(panel).toContainText('No hop yet: this machine connects directly.');
	await expect(panel.getByRole('button')).toHaveText(['Add hop', 'Fork at this machine']);
	await panel.getByRole('button', { name: 'Fork at this machine' }).click();
	// With no hop before the fork, what leaves there leaves this machine directly.
	expect(await mapLines(page)).toEqual([
		'',
		'1 List … not filled in Target',
		'Everything else Target'
	]);
	await choices(page, 1).getByLabel('gfw').check();
	// The hops of a branch are added where it lists them: after those it has, as its exit node.
	await panel.getByRole('button', { name: 'Add hop' }).click();
	await expect(hopsOf(row(page, '1'))).toHaveCount(2);
	await expect(hopsOf(row(page, '1')).nth(1)).toHaveAttribute('aria-current', 'true');
	await expect(title(page)).toHaveText('Hop 1 · exit node');
	await expect(hopUrls(page)).toBeFocused();
	await hopUrls(page).fill('socks5://exit.example:1080');
	await hopsOf(row(page, '1')).nth(0).click();
	await expect(title(page)).toHaveText('Hop 2 · dialed from this machine');
	await hopUrls(page).fill('ssh://ops@entry.example:22');
	expect(await mapLines(page)).toEqual([
		'',
		'1 List gfw entry.example ssh exit.example socks5 Target',
		'Everything else Target'
	]);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(heading(page)).toHaveText('split');
	expect(api.rules.find((rule) => rule.name === 'split')?.forward).toEqual({
		routes: [
			{
				match: { list: ['gfw'] },
				way: [{ lb: ['socks5://exit.example:1080'] }, { lb: ['ssh://ops@entry.example:22'] }]
			}
		]
	});
});

test('countries are chosen from all of them by searching, never typed', async ({ page, api }) => {
	await page.goto('/#/rules/home');
	await head(page, '2').click();
	const panel = exitPanel(page);
	const picker = choices(page, 1);
	// What the route matches by shows as the countries they are, each to be taken out.
	await expect(picker.locator('[data-picked]')).toHaveText([
		/China\s*CN/,
		'Private and reserved addresses'
	]);
	await expect(panel.getByRole('textbox')).toHaveCount(0);
	await expect(picker.locator('[data-picker-panel]')).toHaveCount(0);

	// The list opens under them with every country, the values that are none first.
	await picker.getByRole('button', { name: 'Change' }).click();
	const search = picker.getByRole('searchbox', { name: 'Search Values of condition 1' });
	await expect(search).toBeFocused();
	const options = picker.getByRole('list').getByRole('checkbox');
	await expect(options).toHaveCount(250);
	await expect(picker.getByRole('list').locator('label').first()).toHaveText(
		'Private and reserved addresses'
	);
	await expect(picker.getByRole('checkbox', { name: /China/ })).toBeChecked();
	// A country is found by its name, and Enter takes the one that is left.
	await search.fill('japa');
	await expect(options).toHaveCount(1);
	await page.keyboard.press('Enter');
	await expect(search).toHaveValue('');
	await expect(picker.locator('[data-picked="jp"]')).toHaveText(/Japan\s*JP/);
	// It is found by its code too, and by words in any order; what matches nothing says so.
	await search.fill('de');
	await expect(picker.getByRole('list').locator('label', { hasText: /DE$/ })).toHaveText(
		/Germany\s*DE/
	);
	await search.fill('states united');
	await picker.getByRole('checkbox', { name: /United States\s*US$/ }).check();
	await search.fill('atlantis');
	await expect(picker.locator('[data-picker-none]')).toHaveText('Nothing matches.');
	await expect(picker.getByText('4 chosen')).toBeVisible();
	// Escape closes the list and leaves the dialogs and the form alone.
	await page.keyboard.press('Escape');
	await expect(picker.locator('[data-picker-panel]')).toHaveCount(0);
	await expect(picker.getByRole('button', { name: 'Change' })).toBeFocused();
	// A chosen value is taken out where it shows, and the map follows.
	await picker.getByRole('button', { name: 'Remove Private and reserved addresses' }).click();
	await expect(picker.locator('[data-picked]')).toHaveCount(3);
	expect((await shown(page)).when).toEqual([['geoip', 'cn, jp, us']]);
	await expect(head(page, '2')).toContainText('Country (GeoIP) cn, jp, us');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.rules.find((rule) => rule.name === 'home')?.forward.routes?.[1]).toEqual({
		match: { geoip: ['cn', 'jp', 'us'] },
		action: 'direct'
	});

	// Without one the save marks the condition, as with any kind that is chosen.
	for (const code of ['cn', 'jp', 'us'])
		await picker.locator(`[data-picked="${code}"]`).getByRole('button').click();
	await expect(picker.getByRole('button', { name: 'Choose' })).toBeVisible();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(kind(page, 1)).toHaveAccessibleDescription(
		'Give at least one value, or remove the condition.'
	);
});

test('without lists a new route starts from domains, and the lists are a link away', async ({
	page,
	api
}) => {
	api.lists = [];
	await page.goto('/#/rules/office');
	await forkAt(page, trunk(page), 'Add after hop 1');
	await expect(kind(page, 1)).toHaveValue('domain');
	// The fork is there now: its next route is added where its routes are.
	expect(await named(adders(page))).toEqual([
		'Add a route before route 1',
		'Add a route before everything else'
	]);
	await kind(page, 1).selectOption('list');
	await expect(choices(page, 1).getByRole('checkbox')).toHaveCount(0);
	await expect(choices(page, 1)).toContainText('No lists yet.');
	await expect(choices(page, 1).getByRole('link', { name: 'Manage lists' })).toHaveAttribute(
		'href',
		'#/lists'
	);
	await wayMap(page).locator('#routes-add').click();
	await expect(rows(page)).toHaveCount(2);
	await expect(title(page)).toHaveText('Route 2');
	// Where the way forks already, the line offers no second fork; a route is added before any row.
	await expect(plus(trunk(page), 'Fork after this machine')).toHaveCount(1);
	await plus(trunk(page), 'Fork after hop 1').click();
	await expect(rows(page)).toHaveCount(3);
	await expect(title(page)).toHaveText('Route 1');
	await adders(page).nth(1).click();
	await expect(rows(page)).toHaveCount(4);
	await expect(title(page)).toHaveText('Route 2');
});

test('the way of a forward does not fork, and a rule that becomes one saves no routes', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/mirror');
	await expect(heading(page)).toHaveText('mirror');
	await expect(wayMap(page)).toBeVisible();
	await expect(rows(page)).toHaveCount(0);
	// Its pluses add a hop, and nothing forks beside them.
	await expect(wayMap(page).locator('[data-gap-hop]')).not.toHaveCount(0);
	await expect(wayMap(page).locator('[data-gap-fork]')).toHaveCount(0);

	await page.goto('/#/rules/home');
	await expect(rows(page)).toHaveCount(4);
	await page.getByRole('radio', { name: 'Port forward' }).check();
	await expect(rows(page)).toHaveCount(0);
	await expect(wayMap(page).locator('[data-routes]')).toHaveCount(0);
	// Back to a proxy, the draft of them is still there.
	await page.getByRole('radio', { name: 'Proxy' }).check();
	await expect(rows(page)).toHaveCount(4);
	await page.getByRole('radio', { name: 'Port forward' }).check();
	await page.getByLabel('Target port', { exact: true }).fill('5432');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.rules.find((rule) => rule.name === 'home')).toEqual({
		name: 'home',
		listen: { host: '127.0.0.1', port: 18300 },
		forward: { port: 5432, way: [{ lb: ['socks5://demo:placeholder@hop-a.example:1080'] }] }
	});
});

test('a route that stops going on keeps the draft of its way and saves none of it', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/home');
	await head(page, '3').click();
	await go(page, 'Reject');
	await expect(hopsOf(row(page, '3'))).toHaveCount(0);
	await expect(listed(page)).toHaveCount(0);
	await expect(rows(page)).toHaveCount(3);
	await expect(lineOf(row(page, '3')).locator('[data-way-end]')).toHaveAttribute(
		'data-way-end',
		'reject'
	);
	// Back on its way, the hops and the routes after them are what they were.
	await go(page, 'More hops');
	await expect(hopsOf(row(page, '3'))).toHaveText([/tokyo\.example\s*http/]);
	await expect(row(page, '3.1')).toHaveCount(1);
	await go(page, 'Leave here');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.rules.find((rule) => rule.name === 'home')?.forward.routes?.[2]).toEqual({
		match: { list: ['gfw'], network: ['tcp'] }
	});
});

test('a kind of condition and an action the server has learnt since are offered by their names, values typed or chosen as it says', async ({
	page,
	api
}) => {
	api.routing = {
		...routingFixture,
		kinds: [
			...routingFixture.kinds!,
			{ name: 'user' },
			{ name: 'inbound', values: ['listener', 'tun', 'tproxy'] }
		],
		actions: [...routingFixture.actions!, 'tarpit']
	};
	await page.goto('/#/rules/office');
	await forkAt(page, trunk(page), 'Add after hop 1');
	expect((await kind(page, 1).locator('option').allTextContents()).slice(-2)).toEqual([
		'inbound',
		'user'
	]);
	await kind(page, 1).selectOption('user');
	await values(page, 1).fill('alice, bob');
	await exitPanel(page).getByRole('button', { name: 'Add condition' }).click();
	await kind(page, 2).selectOption('inbound');
	await choices(page, 2).getByLabel('tun').check();
	await expect(then(page).locator('label')).toHaveText([
		...TARGETS.slice(0, -1),
		'tarpit',
		'Another rule'
	]);
	await go(page, 'tarpit');
	// The map names them as the server does.
	expect((await mapLines(page))[1]).toBe('1 user alice, bob inbound tun tarpit');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.rules.find((rule) => rule.name === 'office')?.forward.routes).toEqual([
		{ match: { user: ['alice', 'bob'], inbound: ['tun'] }, action: 'tarpit' }
	]);
});

test('without the answer of the server the editor offers the kinds it knows, and keeps a list that is gone visible', async ({
	page,
	api,
	failures
}) => {
	failures.allow = (entry) =>
		entry.startsWith('requestfailed:') || entry.includes('ERR_CONNECTION_REFUSED');
	api.down.add('/apis/configs/routing');
	api.lists = [{ name: 'mine', entries: ['example.com'] }];
	await page.goto('/#/rules/home');
	await expect(rows(page)).toHaveCount(4);
	await head(page, '3').click();
	// gfw is no list of the configuration any more: it shows, to be taken out.
	expect(await choices(page, 1).getByRole('checkbox').count()).toBe(2);
	await expect(choices(page, 1).getByLabel('gfw')).toBeChecked();
	await expect(choices(page, 1).getByLabel('mine')).not.toBeChecked();
	expect(await kind(page, 1).locator('option').allTextContents()).toContain('Country (GeoIP)');
	await expect(choices(page, 2).getByLabel('tcp')).toBeChecked();
	// Only the server knows every country: without it the codes are typed.
	await head(page, '2').click();
	await expect(values(page, 1)).toHaveValue('cn, private');
});

test('the map follows the language, the countries by their names in it', async ({ page }) => {
	await page.goto('/?lang=zh#/rules/home');
	const panel = exitPanel(page);
	await expect(rows(page)).toHaveCount(4);
	expect(await mapLines(page)).toEqual([
		'hop-a.example socks5',
		'1 域名 ads.example, *.tracker.example 拒绝',
		'2 国家/地区（GeoIP） cn, private 直连 目标',
		'3 列表 gfw 网络 tcp tokyo.example http',
		'3.1 目标端口 22 osaka.example ssh 目标',
		'其余连接 目标',
		'其余连接 目标'
	]);
	expect(await places(trunk(page))).toEqual(['在本机之后添加', '在跳板节点 1 之后添加']);
	await expect(exitPanel(page).getByRole('heading')).toHaveText(
		'跳板节点 1 · 出口节点 · 由本机连接'
	);
	await expect(page.locator('[data-map-hint]')).toHaveText(
		'点节点、分流规则或“其余连接”来编辑它；线上的 + 在那里添加节点，旁边的分叉在那里分流；分流规则之间的分叉在那里添加一条。'
	);
	await head(page, '1').click();
	await expect(title(page)).toHaveText('分流规则 1');
	await expect(
		panel.getByRole('combobox', { name: '条件 1', exact: true }).locator('option:checked')
	).toHaveText('域名');
	const zhThen = panel.getByRole('group', { name: '去向', exact: true });
	await expect(zhThen.getByRole('radio', { name: '拒绝', exact: true })).toBeChecked();
	await expect(zhThen).toContainText('匹配的连接被拒绝。');
	await head(page, '2').click();
	await expect(panel.locator('[data-picked]')).toHaveText([/中国\s*CN/, '私有和保留地址']);
	await panel.getByRole('button', { name: '更改' }).click();
	await panel.getByRole('searchbox').fill('日本');
	await expect(panel.getByRole('list').getByRole('checkbox')).toHaveCount(1);
	await head(page, '3').click();
	await expect(zhThen.locator('label')).toHaveText([
		'继续走节点',
		'从这里出去',
		'本机直连',
		'拒绝',
		'交给规则'
	]);
	await expect(zhThen).toContainText('匹配的连接继续经过这条规则自己的节点，之后还能再分流。');
	// Beside a plus on a line the way forks there; among the rows of a fork routes are added.
	await expect
		.poll(() => named(trunk(page).locator('[data-gap-fork]')))
		.toEqual(['在本机之后分流', '在跳板节点 1 之后分流']);
	await head(page, '3.1').click();
	await expect(title(page)).toHaveText('分流规则 3.1');
	await restHead(page).click();
	await expect(title(page)).toHaveText('其余连接');
	await expect(adders(page).last()).toHaveAccessibleName('在“其余连接”之前添加分流规则');
});

test('the overview draws the map of a rule as its editor does, with nothing to pick or add', async ({
	page
}) => {
	await page.goto('/');
	const mapOf = (name: string) =>
		cards(page)
			.filter({ has: page.getByRole('link', { name, exact: true }) })
			.locator('[data-way-map]');
	// The tree it is: under the fork a route each to where it ends, those after the way of another
	// under it, and the connections none of them matches last.
	const home = mapOf('home');
	expect(await linesOf(home)).toEqual([
		'hop-a.example socks5',
		'1 Domain ads.example, *.tracker.example reject',
		'2 Country (GeoIP) cn, private direct Target',
		'3 List gfw Network tcp tokyo.example http',
		'3.1 Destination port 22 osaka.example ssh Target',
		'Everything else Target',
		'Everything else Target'
	]);
	await expect(home.locator('[data-route="3"] [data-route]')).toHaveAttribute('data-route', '3.1');
	// Above this machine, where the clients connect.
	await expect(home.locator('[data-way-end="clients"]')).toContainText('127.0.0.1:18300');
	await expect(home.locator('[data-gap], [data-route-add]')).toHaveCount(0);
	await expect(home.getByRole('button', { name: /Route|Everything else/ })).toHaveCount(0);
	// A rule whose way does not fork shows none.
	await expect(mapOf('office').locator('[data-routes]')).toHaveCount(0);
	expect(await linesOf(mapOf('office'))).toEqual([
		'bastion.example ssh +1 hop-a.example socks5 Target'
	]);
});

test('the statistics of a rule whose way forks go on down its routes as its own way does: each route with its traffic, its hops and where it ends, whose connections are listed apart', async ({
	page,
	api
}) => {
	api.snapshot.rules = [...(api.snapshot.rules ?? []), structuredClone(routedStatsFixture)];
	await page.goto('/#/stats');
	const home = page.locator('[data-rule="home"]');
	await home.locator('[data-header-toggle]').click();
	const chain = home.getByRole('list', { name: 'Chain' });
	// Its own way is one hop; the routes turn off the line after it, in place of one target.
	expect(
		await chain
			.locator('> [data-stage]')
			.evaluateAll((stages) => stages.map((stage) => stage.getAttribute('data-stage')))
	).toEqual(['clients', 'local', 'forward-0', 'fork']);
	const route = (number: string) => chain.locator(`[data-route="${number}"]`);
	const headOf = (line: Locator) => line.locator('> ol > [data-route-head]');
	const endOf = (line: Locator) => line.locator('> ol > [data-route-end]');
	await expect(chain.locator('[data-routes="root"] > li')).toHaveCount(4);
	// Each route says what it matches with the traffic of what took it.
	await expect(headOf(route('1'))).toContainText('Domain ads.example, *.tracker.example');
	await expect(headOf(route('1')).locator('[data-failures] dd')).toHaveText('4 / 4');
	await expect(endOf(route('1'))).toHaveAttribute('data-route-end', 'reject');
	await expect(headOf(route('2')).locator('[data-connections] dd')).toHaveText('0 / 2');
	await expect(endOf(route('2'))).toHaveAttribute('data-route-end', 'direct');
	await expect(endOf(route('2'))).toContainText('direct');
	await expect(endOf(route('2'))).toContainText('No current connections');
	// Route 3 goes on through tokyo, with its own statistics, and forks again under it.
	await expect(headOf(route('3')).locator('[data-connections] dd')).toHaveText('1 / 3');
	const tokyo = route('3').locator('> ol > [data-route-hop="1"]');
	await expect(tokyo).toContainText('Hop 2');
	await expect(tokyo.locator('[data-parent]')).toHaveText('via Hop 1');
	await expect(tokyo.locator('[data-endpoint]')).toContainText('tokyo.example:8080');
	const osaka = route('3.1').locator('> ol > [data-route-hop="2"]');
	await expect(osaka.locator('[data-parent]')).toHaveText('via Hop 2');
	await expect(osaka.locator('[data-endpoint]')).toContainText('osaka.example:22');
	await expect(headOf(route('3.1')).locator('[data-connections] dd')).toHaveText('1 / 1');
	const rest = chain.locator('[data-route-rest="2.*"]');
	await expect(rest).toContainText('Everything else');
	await expect(rest.locator('[data-connections] dd')).toHaveText('0 / 2');
	// Where a line reaches the target it counts the connections open there, which link to them.
	const live = endOf(route('3.1')).locator('a');
	await expect(live).toHaveText('1 connections');
	await expect(live).toHaveAttribute('href', '#/connections?rule=home&route=2.0');
	await expect(chain.locator('[data-route-rest="*"] [data-route-end] a')).toHaveAttribute(
		'href',
		'#/connections?rule=home&route=*'
	);
	await live.click();
	await expect(page).toHaveURL(/#\/connections\?rule=home&route=2\.0$/);
	const filter = page.locator('[data-route-filter]');
	await expect(filter).toHaveText('Route 3.1');
	await expect(page.locator('[data-connection]')).toHaveCount(1);
	await expect(page.locator('[data-connection]')).toContainText('git.example:22');
	// Route 3 holds 3.1 and what none of its fork matched.
	await page.goto('/#/connections?rule=home&route=2');
	await expect(filter).toHaveText('Route 3');
	await expect(page.locator('[data-connection]')).toHaveCount(1);
	await page.goto('/#/connections?rule=home&route=*');
	await expect(filter).toHaveText('Everything else');
	await expect(page.locator('[data-connection]')).toContainText('example.com:443');
	// A connection names the route it took, which lists those that took it too.
	await page.locator('[data-connection] [data-header-toggle]').click();
	await expect(page.locator('[data-route-taken]')).toHaveText('Everything else');
	// Cleared, the connections of the rule are all listed again.
	await filter.getByRole('button', { name: 'Show the connections of every route' }).click();
	await expect(page).toHaveURL(/#\/connections\?rule=home$/);
	await expect(filter).toHaveCount(0);
	await expect(page.locator('[data-connection]')).toHaveCount(2);
});

test('conditions are put together by all or any of them, a group counts as one, and Not turns one around', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/home');
	await expect(heading(page)).toHaveText('home');
	const panel = exitPanel(page);
	const combine = panel.getByRole('combobox', { name: 'How these conditions combine' });
	await head(page, '1').click();
	// One condition has nothing to be put together with.
	await expect(combine).toHaveCount(0);
	// Not the domains, and a group of which any will do: port 443, or anything but UDP.
	await panel.getByRole('button', { name: 'Not condition 1', exact: true }).click();
	await expect(panel.getByRole('button', { name: 'Not condition 1', exact: true })).toHaveAttribute(
		'aria-pressed',
		'true'
	);
	await panel.getByRole('button', { name: 'Add group', exact: true }).click();
	const group = panel.getByRole('group', { name: 'Group of conditions' });
	await expect(combine).toHaveCount(2);
	await expect(combine.first()).toHaveValue('and');
	await expect(group.getByRole('combobox', { name: 'How these conditions combine' })).toHaveValue(
		'or'
	);
	await expect(kind(page, 2)).toBeFocused();
	await kind(page, 2).selectOption('port');
	await values(page, 2).fill('443');
	await group.getByRole('button', { name: 'Add condition', exact: true }).click();
	await kind(page, 3).selectOption('network');
	await choices(page, 3).getByLabel('udp').check();
	await panel.getByRole('button', { name: 'Not condition 3', exact: true }).click();
	// The map reads them with the words between them.
	expect((await mapLines(page))[1]).toBe(
		'1 not Domain ads.example, *.tracker.example ( Destination port 443 or not Network udp ) reject'
	);
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(page)).toHaveCount(0);
	const saved = {
		match: {
			not: [{ domain: ['ads.example', '*.tracker.example'] }],
			or: [{ port: ['443'] }, { not: [{ network: ['udp'] }] }]
		},
		action: 'reject'
	};
	expect(api.rules.find((rule) => rule.name === 'home')?.forward.routes?.[0]).toEqual(saved);
	// Read again, it is the same conditions; any of them at the top is one or.
	await page.reload();
	await head(page, '1').click();
	await expect(combine).toHaveCount(2);
	await combine.first().selectOption('or');
	expect((await mapLines(page))[1]).toBe(
		'1 not Domain ads.example, *.tracker.example or ( Destination port 443 or not Network udp ) reject'
	);
	// Without the group, and not negated, the route is as it was.
	await panel.getByRole('button', { name: 'Remove group', exact: true }).click();
	await expect(group).toHaveCount(0);
	await panel.getByRole('button', { name: 'Not condition 1', exact: true }).click();
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.rules.find((rule) => rule.name === 'home')?.forward.routes?.[0]).toEqual({
		match: { domain: ['ads.example', '*.tracker.example'] },
		action: 'reject'
	});
	// The card of the rule reads the conditions the same way.
	api.rules.find((rule) => rule.name === 'home')!.forward.routes![0] = saved;
	await page.goto('/#/');
	const card = cards(page).filter({ hasText: 'home' });
	await expect
		.poll(async () => (await linesOf(card.locator('[data-way-map]')))[1])
		.toBe(
			'1 not Domain ads.example, *.tracker.example ( Destination port 443 or not Network udp ) reject'
		);
});

test('a route hands its connections to another proxy rule, chosen among them, which the map, the overview and the test name', async ({
	page,
	api
}) => {
	// Matched by a domain, which the test tells.
	api.rules.find((entry) => entry.name === 'home')!.forward.routes![2].match = {
		domain: ['example.org']
	};
	await page.goto('/#/rules/home');
	await expect(heading(page)).toHaveText('home');
	await head(page, '3').click();
	await go(page, 'Another rule');
	// The first of the others is chosen; none of them is the rule itself, nor a forward.
	const rule = exitPanel(page).getByRole('combobox', { name: 'Rule', exact: true });
	const others = api.rules
		.filter((entry) => entry.name !== 'home' && !entry.forward.port && !entry.forward.virtual)
		.map((entry) => entry.name);
	await expect(rule.locator('option')).toHaveText(others);
	await expect(rule).toHaveValue(others[0]);
	await rule.selectOption('lab');
	await expect(exitPanel(page).locator('[data-route-target]')).toHaveAttribute(
		'data-route-target',
		'rule'
	);
	await expect(exitPanel(page)).toContainText(
		'from this machine, not through the hops before this fork'
	);
	// It ends the path: no hops of its own, on the map as the rule it goes on as.
	await expect(hopsOf(row(page, '3'))).toHaveCount(0);
	await expect(row(page, '3.1')).toHaveCount(0);
	const end = lineOf(row(page, '3')).locator('[data-way-end]');
	await expect(end).toHaveAttribute('data-way-end', 'rule');
	await expect(end).toHaveText('rule lab');

	// The test says the connection goes on as that rule forwards it.
	const test = page.locator('[data-route-test]');
	await test.getByRole('textbox', { name: 'Test a destination' }).fill('example.org');
	await test.getByRole('button', { name: 'Test', exact: true }).click();
	await expect(test.locator('[data-route-test-path]')).toHaveText('Takes Route 3');
	await expect(test.locator('[data-route-test-end]')).toHaveText(
		/It goes on as rule lab forwards it\s*by none of its routes\./
	);
	expect(api.traced.at(-1)!.routes[2]).toEqual({
		match: { domain: ['example.org'] },
		rule: 'lab'
	});

	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.rules.find((entry) => entry.name === 'home')?.forward.routes?.[2]).toEqual({
		match: { domain: ['example.org'] },
		rule: 'lab'
	});
	// Read again, it is chosen as it was.
	await page.reload();
	await head(page, '3').click();
	await expect(rule).toHaveValue('lab');

	// The card of the rule on the overview draws it too.
	await page.goto('/#/');
	await expect(cards(page).filter({ hasText: 'home' }).locator('[data-way-end="rule"]')).toHaveText(
		'rule lab'
	);
});

test('a way that forks tests a destination against its routes as they are edited, and marks the path it takes', async ({
	page,
	api
}) => {
	// A way without a fork has nothing to test.
	await page.goto('/#/rules/office');
	await expect(heading(page)).toHaveText('office');
	await expect(page.locator('[data-route-test]')).toHaveCount(0);

	api.rules.find((rule) => rule.name === 'home')!.forward.routes![2] = {
		match: { not: { domain: '*.lan' } },
		way: ['http://tokyo.example:8080'],
		routes: [{ match: { port: ['22'] }, way: ['ssh://ops@osaka.example:22'] }]
	};
	await page.goto('/#/rules/home');
	await expect(heading(page)).toHaveText('home');
	const test = page.locator('[data-route-test]');
	const address = test.getByRole('textbox', { name: 'Test a destination' });
	const run = test.getByRole('button', { name: 'Test', exact: true });
	const result = test.locator('[data-route-test-result]');
	const traced = wayMap(page).locator('[data-traced]');
	await expect(run).toBeDisabled();
	await expect(result).toHaveCount(0);

	// The first route that matches decides: refused.
	await address.fill('x.tracker.example');
	await run.click();
	await expect(result.locator('[data-route-test-path]')).toHaveText('Takes Route 1');
	await expect(result.locator('[data-route-test-end]')).toHaveText('The connection is refused.');
	await expect(result).toContainText('x.tracker.example');
	await expect(result).toContainText(':443 tcp');
	await expect(traced).toHaveCount(1);
	await expect(row(page, '1')).toHaveAttribute('data-traced', '');

	// Along the way of a route to the route after it, out of its exit node; Enter tests too.
	await address.fill('example.org:22');
	await address.press('Enter');
	await expect(result.locator('[data-route-test-path]')).toHaveText(
		/Takes\s+Route 3\s*→\s*Route 3\.1/
	);
	await expect(result.locator('[data-route-test-end]')).toHaveText(
		/It leaves from\s*osaka\.example\s*ssh/
	);
	await expect(traced).toHaveCount(2);
	await expect(row(page, '3.1')).toHaveAttribute('data-traced', '');

	// No route after the way of the third matches port 443: out where that fork is.
	await address.fill('example.org');
	await run.click();
	await expect(result.locator('[data-route-test-path]')).toHaveText('Takes Route 3');
	await expect(result.locator('[data-route-test-end]')).toHaveText(
		/It leaves from\s*tokyo\.example\s*http/
	);

	// None of the routes of the rule: out after the hop of the rule.
	await address.fill('printer.lan');
	await run.click();
	await expect(result.locator('[data-route-test-path]')).toHaveText(
		'No route matches it: it leaves where the fork is.'
	);
	await expect(result.locator('[data-route-test-end]')).toHaveText(
		/It leaves from\s*hop-a\.example\s*socks5/
	);
	await expect(traced).toHaveCount(0);

	// As though sniffing told ssh: without a port it is that of ssh, and the route of port 22 takes it.
	const protocol = test.getByRole('combobox', { name: 'Protocol of the test' });
	const network = test.getByRole('combobox', { name: 'Network of the test' });
	await expect(protocol).toHaveValue('');
	await protocol.selectOption('ssh');
	await address.fill('example.org');
	await run.click();
	await expect(result.locator('[data-route-test-path]')).toHaveText(
		/Takes\s+Route 3\s*→\s*Route 3\.1/
	);
	await expect(result).toContainText(/:22\s+tcp ssh/);
	expect(api.traced.at(-1)).toMatchObject({
		address: 'example.org',
		network: 'tcp',
		protocol: 'ssh'
	});
	// QUIC is carried over UDP alone: choosing it chooses UDP, and choosing TCP again lets it go.
	await protocol.selectOption('quic');
	await expect(network).toHaveValue('udp');
	await network.selectOption('tcp');
	await expect(protocol).toHaveValue('');
	await address.fill('printer.lan');

	// The routes are tested as they are edited, unsaved: an edit takes the answer away, and the
	// next test is of the routes as they are then.
	await head(page, '2').click();
	await kind(page, 1).selectOption('domain');
	await values(page, 1).fill('*.lan');
	await expect(result).toHaveCount(0);
	await run.click();
	await expect(result.locator('[data-route-test-path]')).toHaveText('Takes Route 2');
	await expect(result.locator('[data-route-test-end]')).toHaveText(
		'It leaves this machine directly.'
	);
	expect(api.traced.at(-1)).toMatchObject({ address: 'printer.lan', network: 'tcp' });
	expect(api.traced.at(-1)!.protocol).toBeUndefined();
	expect(api.traced.at(-1)!.routes[1]).toEqual({ match: { domain: ['*.lan'] }, action: 'direct' });
	expect(api.writes).toEqual([]);

	// By UDP, in Chinese.
	await page.goto('/?lang=zh#/rules/home');
	await expect(heading(page)).toHaveText('home');
	await test.getByRole('combobox', { name: '测试用的网络' }).selectOption('udp');
	await test.getByRole('textbox', { name: '分流测试' }).fill('ads.example');
	await test.getByRole('button', { name: '测试', exact: true }).click();
	await expect(result.locator('[data-route-test-path]')).toHaveText('命中 分流规则 1');
	await expect(result.locator('[data-route-test-end]')).toHaveText('连接被拒绝。');
	await expect(result).toContainText(':443 udp');
});
