import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import {
	rulesFixture,
	snapshotFixture,
	statusFixture,
	modesFixture,
	tproxyStatusFixture,
	tunStatusFixture,
	virtualRulesFixture
} from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { STATUS_INTERVAL_MS } from '../lib/status.svelte';
import { toasts } from '../lib/toast.svelte';
import { trend } from '../lib/trend.svelte';
import type { Rule, Snapshot, Status } from '../lib/types';
import {
	type Call,
	click,
	compact,
	loadingAnnounced,
	overviewQueries,
	settle,
	stubOverviewApi
} from '../test/overviewHarness';

// The overview's rule cards: their switches and actions, the grid, the drawn route and the runtime rows.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let rules: Rule[];
let runtime: Status;
let snapshot: Snapshot;
let calls: Call[];
let fail: Map<string, string>;
let delay: Map<string, Promise<void>>;
let lost: Set<string>;

function stubApi() {
	rules = structuredClone(rulesFixture);
	runtime = structuredClone(statusFixture);
	snapshot = structuredClone(snapshotFixture);
	calls = [];
	fail = new Map();
	delay = new Map();
	lost = new Set();
	stubOverviewApi(() => ({ rules, runtime, snapshot, calls, fail, delay, lost }));
}

const { breadcrumb, card, cards, grid, names, pageHeader, peersOf, toggle, tooltipText } =
	overviewQueries(() => target);

async function render(path = '/') {
	history.replaceState(null, '', path);
	target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target });
	flushSync();
	await settle();
}

function teardown() {
	if (app) unmount(app);
	app = null;
	target?.remove();
}

beforeEach(() => {
	vi.useFakeTimers();
	stubApi();
});

afterEach(() => {
	teardown();
	toasts.clear();
	trend.reset();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
	localStorage.clear();
	document.documentElement.lang = 'en';
	document.body.innerHTML = '';
});

test('every card has an accessible switch that mirrors the configured state, labelled in en and zh', async () => {
	await render();
	const switches = cards().map((element) =>
		element.querySelector<HTMLInputElement>('[role="switch"]')!
	);
	expect(switches.map((element) => element.checked)).toEqual([true, true, true, false]);
	expect(switches.map((element) => element.getAttribute('aria-label'))).toEqual([
		'Enabled',
		'Enabled',
		'Enabled',
		'Enabled'
	]);
	expect(switches.every((element) => element.type === 'checkbox' && !element.disabled)).toBe(true);
	// The runtime chip stays a separate fact: "enabled" is configuration, "running" is what happens.
	expect(
		cards().map((element) => element.querySelector('[data-state]')?.getAttribute('data-state'))
	).toEqual(['running', 'running', 'retrying', 'disabled']);
	teardown();
	await render('/?lang=zh#/');
	expect(toggle('office').getAttribute('aria-label')).toBe('启用');
});

test('the overview manages the rules: a New rule card closes the grid and Edit, Duplicate, Traffic by Rule, Delete sit on every card', async () => {
	await render();
	expect(pageHeader().querySelector('a[href="#/new"]')).toBeNull();
	const create = grid().lastElementChild!;
	expect([create.tagName, create.getAttribute('href'), create.textContent?.trim()]).toEqual([
		'A',
		'#/new',
		'New rule'
	]);
	expect(create.previousElementSibling?.tagName).toBe('ARTICLE');
	expect(target.querySelectorAll('main a[href="#/new"]')).toHaveLength(1);
	for (const element of cards()) {
		const controls = Array.from(element.querySelectorAll('footer a, footer button')).map(
			(control) => [control.tagName, control.getAttribute('aria-label')]
		);
		expect(controls).toEqual([
			['A', 'Edit'],
			['A', 'Duplicate rule'],
			['A', 'Traffic by Rule'],
			['BUTTON', 'Delete']
		]);
	}
	expect(target.querySelector('nav a[href="#/rules"]')).toBeNull();
	// The editor belongs to the overview's entry, which is where rules are managed.
	click(card('office').querySelector('a[href="#/rules/office"]'));
	await settle();
	expect(target.querySelector('nav a[aria-current="page"]')?.getAttribute('href')).toBe('#/');
	expect(breadcrumb()?.getAttribute('href')).toBe('#/');
	expect(breadcrumb()?.textContent?.trim()).toBe('Rules');
});

test('an empty list shows only the New rule card', async () => {
	rules = [];
	await render('/#/');
	expect(target.querySelector('main h1')?.textContent).toBe('Rules');
	expect(cards()).toEqual([]);
	expect(target.querySelector('main section[aria-label="Rules"]')?.textContent).not.toContain(
		'No rules yet.'
	);
	expect(
		Array.from(grid().children).map((element) => [element.tagName, element.getAttribute('href')])
	).toEqual([['A', '#/new']]);
	expect(pageHeader().querySelector('a[href="#/new"]')).toBeNull();
	teardown();
	rules = structuredClone(rulesFixture);
	await render('/?lang=zh#/');
	const trailing = card('office').parentElement!.lastElementChild;
	expect(trailing?.getAttribute('href')).toBe('#/new');
	expect(trailing?.textContent?.trim()).toBe('新建规则');
	expect(card('office').querySelector('footer button')?.getAttribute('aria-label')).toBe('删除');
});

test('the card grid follows its own width, titles wrap to two lines instead of truncating and addresses break only when they must', async () => {
	await render();
	const rulesGrid = grid();
	expect(rulesGrid.className).toContain('grid-cols-[repeat(auto-fill,minmax(');
	expect(rulesGrid.className).not.toMatch(/\b(sm|xl):grid-cols-/);
	let container: HTMLElement | null = rulesGrid;
	while (container && !container.classList.contains('@container'))
		container = container.parentElement;
	expect(container).not.toBeNull();
	expect(container!.closest('main')).not.toBeNull();
	for (const name of names()) {
		const title = card(name!).querySelector<HTMLElement>('header a')!;
		expect(title.classList.contains('line-clamp-2'), name).toBe(true);
		expect(title.classList.contains('break-words'), name).toBe(true);
		expect(title.classList.contains('truncate'), name).toBe(false);
		const addresses = Array.from(
			card(name!).querySelectorAll<HTMLElement>('[data-route-address].font-mono')
		);
		// The entry always, the target unless a proxy client picks it.
		expect(addresses.length, name).toBe(
			rules.find((rule) => rule.name === name)!.forward.port ? 2 : 1
		);
		for (const address of addresses) {
			expect(address.classList.contains('break-all'), name).toBe(false);
			expect(address.classList.contains('[overflow-wrap:anywhere]'), name).toBe(true);
		}
	}
});

test('while the rule list is pending the grid holds three card skeletons behind a busy section; the cards then land in that same grid', async () => {
	let release!: () => void;
	delay.set(
		'GET /apis/configs/rules',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await render();
	const section = target.querySelector<HTMLElement>('main section[aria-label="Rules"]')!;
	expect(section.getAttribute('aria-busy')).toBe('true');
	expect(loadingAnnounced(section)).toBe(true);
	const before = grid();
	expect(before.querySelectorAll('[data-skeleton-card]')).toHaveLength(3);
	const bars = Array.from(before.querySelectorAll('[data-skeleton]'));
	expect(bars.length).toBeGreaterThan(3);
	expect(bars.every((bar) => bar.getAttribute('aria-hidden') === 'true')).toBe(true);
	expect(bars.every((bar) => bar.textContent === '')).toBe(true);
	expect(before.querySelectorAll('article')).toHaveLength(0);
	release();
	await settle();
	expect(section.getAttribute('aria-busy')).not.toBe('true');
	expect(loadingAnnounced(section)).toBe(false);
	// The same grid element: what lands does not move.
	const after = grid();
	expect(after).toBe(before);
	expect(after.className).toBe(before.className);
	expect(after.querySelectorAll('[data-skeleton], [data-skeleton-card]')).toHaveLength(0);
	expect(cards()).toHaveLength(4);
	expect(after.lastElementChild?.getAttribute('href')).toBe('#/new');
});

test('a card draws its route: a multi-hop listen chain carries a remote entry back here, the exit chain runs on to the target, hops name their role with masked URLs', async () => {
	rules.push(
		{
			name: 'deep-listen',
			listen: {
				host: '0.0.0.0',
				port: 8443,
				way: ['ssh://ops:secret@public.example:22', 'ssh://ops@dmz.example:22']
			},
			forward: { host: '127.0.0.1', port: 3000 }
		},
		{
			name: 'both-ways',
			listen: { host: '0.0.0.0', port: 9000, way: ['ssh://ops@edge.example:22'] },
			forward: { way: ['ssh://ops@exit-us.example:22', 'socks5://mid.example:1080'] }
		}
	);
	await render();
	const steps = (name: string) =>
		Array.from(card(name).querySelectorAll<HTMLElement>('[data-route] > li')).map(
			(step) => step.dataset.routeNode ?? step.dataset.routeSegment
		);
	const hops = (name: string, role: 'listen' | 'forward') =>
		Array.from(card(name).querySelectorAll(`[data-route-segment="${role}"] [data-route-hop]`)).map(
			(hop) => hop.textContent?.trim()
		);
	// A local entry is this machine itself: no listen chain, no separate machine node.
	expect(steps('office')).toEqual(['entry', 'forward', 'target']);
	expect(steps('deep-listen')).toEqual(['entry', 'listen', 'local', 'forward', 'target']);
	expect(steps('both-ways')).toEqual(['entry', 'listen', 'local', 'forward', 'target']);
	expect(compact(card('deep-listen').querySelector('[data-route-node="entry"]'))).toBe(
		'Listens on public.example 0.0.0.0:8443'
	);
	expect(hops('deep-listen', 'listen')).toEqual(['public.example ssh', 'dmz.example ssh']);
	expect(hops('deep-listen', 'forward')).toEqual([]);
	expect(compact(card('deep-listen').querySelector('[data-route-segment="forward"]'))).toBe(
		'Exit chain \u00b7 direct'
	);
	expect(hops('both-ways', 'listen')).toEqual(['edge.example ssh']);
	expect(hops('both-ways', 'forward')).toEqual(['mid.example socks5', 'exit-us.example ssh']);
	expect(compact(card('both-ways').querySelector('[data-route-segment="listen"] p'))).toBe(
		'Listen chain \u00b7 1 hop'
	);
	expect(compact(card('both-ways').querySelector('[data-route-segment="forward"] p'))).toBe(
		'Exit chain \u00b7 2 hops'
	);
	// A listen chain is drawn dashed, an exit chain solid.
	const rail = (name: string, role: string) =>
		card(name).querySelector(`[data-route-segment="${role}"] [aria-hidden="true"] span`)!;
	expect(rail('both-ways', 'listen').classList.contains('border-dashed')).toBe(true);
	expect(rail('both-ways', 'forward').classList.contains('border-dashed')).toBe(false);

	// A hop chip names its role and masked URLs, and opens a card with each proxy server.
	const chip = card('deep-listen').querySelector<HTMLElement>(
		'[data-route-segment="listen"] [data-route-hop] button'
	)!;
	expect(chip.getAttribute('aria-label')).toBe(
		'Hop 1 \u00b7 binds the port\nssh://xxxxx@public.example:22'
	);
	chip.click();
	flushSync();
	const proxy = target.querySelector<HTMLElement>('#inspect')!;
	expect(proxy.dataset.inspect).toBe('proxy');
	expect(compact(proxy.querySelector('[data-inspect-value]'))).toBe('Hop 1 \u00b7 binds the port');
	expect(compact(proxy.querySelector('[data-inspect-server]'))).toBe('ssh public.example:22');
	expect(target.innerHTML).not.toContain('secret');
});

test('virtual cards label channels as virtual:// and link peers by channel; a dangling target warns; disabling the exit makes its entries dangling', async () => {
	rules.push(...structuredClone(virtualRulesFixture));
	await render();
	expect(names()).toEqual([
		'office',
		'mirror',
		'db-tunnel',
		'lab',
		'shared-exit',
		'lan-entry',
		'orphan'
	]);
	const node = (name: string, kind: 'entry' | 'target') =>
		card(name).querySelector(`[data-route-node="${kind}"]`)!;
	expect(compact(card('shared-exit').querySelector('header p'))).toBe('Proxy');
	expect(node('shared-exit', 'entry').textContent).toContain('Listens on a virtual channel');
	expect(node('shared-exit', 'entry').textContent).toContain('virtual://exit');
	expect(compact(node('shared-exit', 'entry').querySelector('[data-virtual-peers]'))).toBe(
		'Incoming rules lan-entry'
	);
	expect(peersOf('shared-exit')).toEqual([['lan-entry', '#/stats?rule=lan-entry']]);
	expect(compact(card('lan-entry').querySelector('header p'))).toBe('Port forward');
	expect(node('lan-entry', 'target').textContent).toContain('Into a virtual channel');
	expect(node('lan-entry', 'target').textContent).toContain('virtual://exit');
	expect(peersOf('lan-entry')).toEqual([['shared-exit', '#/stats?rule=shared-exit']]);
	expect(peersOf('orphan')).toEqual([]);
	expect(compact(card('orphan').querySelector('[data-virtual-peers]'))).toBe(
		'No enabled rule listens on this channel.'
	);
	for (const name of ['office', 'mirror', 'db-tunnel', 'lab']) {
		expect(card(name).querySelector('[data-virtual-peers]')).toBeNull();
	}

	click(toggle('shared-exit'));
	await settle();
	expect(rules.find((rule) => rule.name === 'shared-exit')?.disabled).toBe(true);
	expect(compact(card('lan-entry').querySelector('[data-virtual-peers]'))).toBe(
		'No enabled rule listens on this channel.'
	);
	// The incoming side lists enabled entries whatever the listener's own state.
	expect(peersOf('shared-exit')).toEqual([['lan-entry', '#/stats?rule=lan-entry']]);
});

// Only the runtime says what a running capture runs on: the TUN's interface or the TPROXY's
// backend, which the tooltip of the card's toggle of the mode tells, as the tray's entry shows it.
for (const scenario of [
	{ entry: 'TUN', mode: 'tun', fixture: tunStatusFixture, value: 'utun5' },
	{ entry: 'TPROXY', mode: 'tproxy', fixture: tproxyStatusFixture, value: 'iptables' }
] as const) {
	test(`a card whose status names a ${scenario.entry} ${scenario.mode === 'tun' ? 'interface' : 'backend'} tells it on its ${scenario.entry} toggle; it goes when the status drops it`, async () => {
		const index = runtime.rules!.findIndex((entry) => entry.name === scenario.fixture.name);
		runtime.rules![index] = structuredClone(scenario.fixture);
		runtime.modes = structuredClone(modesFixture);
		runtime.modes.tun.rule = undefined;
		runtime.modes.tproxy.rule = undefined;
		runtime.modes[scenario.mode].rule = 'office';
		await render();
		const modeToggle = () =>
			card('office').querySelector<HTMLElement>(
				`[data-rule-modes] [data-mode="${scenario.mode}"]`
			)!;
		const tip = () => {
			modeToggle().dispatchEvent(new Event('pointerenter'));
			flushSync();
			return tooltipText();
		};
		expect(modeToggle().getAttribute('aria-pressed')).toBe('true');
		expect(modeToggle().dataset.state).toBe('on');
		expect(modeToggle().dataset.detail).toBe(scenario.value);
		expect(tip()).toBe(`${scenario.entry}: On \u00b7 ${scenario.value}. Click to turn it off.`);
		expect(compact(card('office').querySelector('header p'))).toBe('Proxy');

		// The next status poll no longer names it: the capture is starting again.
		delete runtime.rules![index][scenario.mode];
		await vi.advanceTimersByTimeAsync(STATUS_INTERVAL_MS);
		await settle();
		expect(modeToggle().dataset.state).toBe('starting');
		expect(modeToggle().dataset.detail).toBeUndefined();
		expect(tip()).toBe(`${scenario.entry}: Starting. Click to turn it off.`);
	});
}
