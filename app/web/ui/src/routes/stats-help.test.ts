import { flushSync, mount, tick, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import App from '../App.svelte';
import type { Snapshot } from '../lib/types';
import {
	NOW,
	settle,
	poll,
	compact,
	click,
	detailsOf,
	bandOf,
	helpNames,
	escape,
	pageQueries,
	resetGlobals,
	stubApi
} from '../test/statsHarness';

// The help buttons and tooltips that explain each statistics concept.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let snapshot: Snapshot;

const { button, rows, tooltipText, helpText, switchLanguage } = pageQueries(() => target);

async function render(hash: string) {
	history.replaceState(null, '', '/' + hash);
	target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target });
	flushSync();
	await settle();
}

beforeEach(() => {
	vi.useFakeTimers();
	vi.setSystemTime(NOW);
	({ snapshot } = stubApi());
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	resetGlobals();
});

test('every statistics concept carries a circled question mark: its definition shows on hover, focus and click without toggling the item, and the arrows name their direction', async () => {
	await render('#/stats');
	// The heading explains the page's scope.
	const pageHelp = button('About Traffic by Rule')!;
	expect(pageHelp.previousElementSibling?.tagName).toBe('H1');
	pageHelp.dispatchEvent(new Event('pointerenter'));
	flushSync();
	// What the page is for, then how it counts.
	expect(tooltipText()).toBe(
		'How much each rule has carried, and how its proxies and destinations are doing. One item per rule with the counters of its listener. Expand a rule for its chain: each hop and proxy URL with its own counters, and the targets.'
	);
	pageHelp.dispatchEvent(new Event('pointerleave'));
	await tick();

	// One help per metric column and per meta cell of a collapsed item, each inside its label.
	const office = rows()[0];
	expect(helpNames(office)).toEqual([
		'About now',
		'About peak',
		'About total',
		'About last',
		'About Connections',
		'About Latency',
		'About Failures'
	]);
	expect(
		Array.from(office.querySelectorAll('[data-help]')).every((help) => help.closest('dt'))
	).toBe(true);
	expect(office.querySelectorAll('button button, button [data-help]')).toHaveLength(0);
	const toggle = button('Expand: office', office)!;
	const peak = button('About peak', office)!;
	click(peak);
	expect(tooltipText()).toBe(
		'Peak: the highest one-second rate seen since the statistics were last reset.'
	);
	expect(toggle.getAttribute('aria-expanded')).toBe('false');
	expect(peak.getAttribute('aria-describedby')).toBe('tooltip');
	// Escape hides it; the button is still there to reopen it.
	escape();
	expect(tooltipText()).toBeNull();
	peak.dispatchEvent(new Event('focusin', { bubbles: true }));
	flushSync();
	expect(tooltipText()).toContain('Peak:');
	peak.dispatchEvent(new Event('focusout', { bubbles: true }));
	await tick();
	expect(tooltipText()).toBeNull();
	button('About Latency', office)!.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(tooltipText()).toBe(
		'Latency: how long the last successful dial took / the average over all successful dials. Connection setup time, not a ping.'
	);
	button('About Connections', office)!.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(tooltipText()).toContain('Behind an SSH hop');
	// The arrows say which way is which.
	const arrows = Array.from(bandOf(office).querySelectorAll('[data-column="rate"] dd > span'));
	expect(arrows.map(compact)).toEqual(['Upload', '12.0 KB/s', 'Download', '1.0 MB/s']);
	arrows[0].dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(tooltipText()).toBe('Upload \u2014 from the client towards the target.');
	arrows[2].dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(tooltipText()).toBe('Download \u2014 from the target back to the client.');
	// Nested bands in the expansion repeat no help; only the dropped-targets hint has one.
	click(toggle);
	expect(helpNames(detailsOf(toggle))).toEqual(['About Targets']);

	// Hosts: the summed peak names its bound; the endpoint count is explained too.
	click(target.querySelector('nav a[href="#/hosts"]')!);
	await settle();
	expect(button('About Proxy Servers')).toBeDefined();
	const bastion = rows('main article[data-host]')[1];
	expect(helpNames(bastion)).toEqual([
		'About Endpoints',
		'About now',
		'About peak (sum)',
		'About total',
		'About last',
		'About Connections',
		'About Latency',
		'About Failures'
	]);
	button('About peak (sum)', bastion)!.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(tooltipText()).toContain('an upper bound');

	// Connections: the four metric helps per item and the path once expanded.
	click(target.querySelector('nav a[href="#/connections"]')!);
	await settle();
	expect(button('About Connections')).toBeDefined();
	const curl = rows('main [data-connection]')[2];
	expect(helpNames(curl)).toEqual(['About now', 'About peak', 'About total', 'About last']);
	click(button('Expand: example.com:443', curl));
	expect(helpNames(curl)).toEqual([
		'About now',
		'About peak',
		'About total',
		'About last',
		'About Path'
	]);
	button('About Path', curl)!.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(tooltipText()).toContain('\u201creused\u201d');
});

test('the overview KPIs and the rule card facts are explained too, and the cards act through icon buttons', async () => {
	await render('#/');
	expect(helpNames(target.querySelector('main section[aria-label="Overview"]')!)).toEqual([
		'About Rules',
		'About Active connections',
		'About Current rate',
		'About Total traffic'
	]);
	button(
		'About Rules',
		target.querySelector('main section[aria-label="Overview"]')!
	)!.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(tooltipText()).toBe(
		'Rules whose listener is running right now, out of all configured rules; the rest are retrying (listen keeps failing, still trying), stopped, disabled, or of unknown state while the status has not loaded.'
	);
	// The KPI rates name their direction for assistive technology.
	expect(compact(target.querySelector('[data-kpi="rate"]'))).toMatch(/^Upload \S+ \S+ Download /);
	// Edit, Duplicate, Traffic by Rule and Delete are icon controls to the same routes and action as before.
	const office = target.querySelector('main article[aria-labelledby]')!;
	const edit = office.querySelector('a[aria-label="Edit"]')!;
	expect(edit.getAttribute('href')).toBe('#/rules/office');
	expect(edit.classList.contains('icon-btn')).toBe(true);
	expect(edit.textContent?.trim()).toBe('');
	expect(edit.querySelector('svg')).not.toBeNull();
	const duplicate = office.querySelector('a[aria-label="Duplicate rule"]')!;
	expect(duplicate.getAttribute('href')).toBe('#/new?rule=office');
	expect(duplicate.classList.contains('icon-btn')).toBe(true);
	expect(duplicate.querySelector('svg')).not.toBeNull();
	const traffic = office.querySelector('a[aria-label="Traffic by Rule"]')!;
	expect(traffic.getAttribute('href')).toBe('#/stats?rule=office');
	expect(traffic.querySelector('svg')).not.toBeNull();
	const remove = office.querySelector('button[aria-label="Delete"]')!;
	expect(remove.classList.contains('icon-btn')).toBe(true);
	expect(remove.querySelector('svg')).not.toBeNull();
	edit.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(tooltipText()).toBe('Edit');
	expect(
		Array.from(office.querySelectorAll('footer a, footer button')).map((control) =>
			control.textContent?.trim()
		)
	).toEqual(['', '', '', '']);
	// The footer rates use the shared arrows, named upload and download (not the hop moves).
	expect(compact(office.querySelector('footer'))).toMatch(/^Upload \S+ \S+ Download /);

	// The facts a rule is managed by carry the definitions the rule list's headers used to.
	expect(helpNames(office)).toEqual([
		'About Mode',
		'About State',
		'About Listen',
		'About Exit chain',
		'About Target'
	]);
	button('About Mode', office)!.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(tooltipText()).toContain('port-forward rule pipes every connection to one target');
	button('About State', office)!.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(tooltipText()).toContain('consecutive failed attempts');
});

test('the connection counts say what they count: a reset keeps the live connections listed but counts only those opened since, in both languages and on the overview', async () => {
	await render('#/stats');
	const office = rows()[0];
	expect(compact(office.querySelector('[data-connections] dd'))).toBe('3 / 120');
	// The server's reset zeroes the aggregate counters yet keeps the live connections.
	snapshot.rules![0].stats.active = 0;
	snapshot.rules![0].stats.total = 0;
	await poll();
	expect(compact(office.querySelector('[data-connections] dd'))).toBe('0 / 0');
	click(button('Expand: office', office)!);
	expect(
		compact(
			detailsOf(button('Collapse: office', office)!).querySelector(
				'a[href="#/connections?rule=office"]'
			)
		)
	).toBe('3 connections');
	let text = helpText('About Connections', office);
	expect(text).toMatch(/still open \/ opened in total/);
	expect(text).toMatch(/since JumpWay started or the (statistics were )?last reset/);
	expect(text).toMatch(/already open at a reset stays listed but is not counted/);
	expect(text).not.toMatch(/open right now/);
	expect(text).toContain('Behind an SSH hop');
	switchLanguage('中文');
	text = helpText('连接说明', office);
	expect(text).toMatch(/仍然打开的 \/ 累计打开的/);
	expect(text).toContain('上次重置以来新建');
	expect(text).toContain('重置时已打开的连接仍会列出，但不计入');
	expect(text).not.toContain('当前打开');
	expect(text).toContain('SSH');

	click(target.querySelector('nav a[href="#/"]')!);
	await settle();
	text = helpText('活动连接说明');
	expect(text).toContain('上次重置以来新建且仍然打开');
	expect(text).not.toContain('当前打开');
	switchLanguage('English');
	text = helpText('About Active connections');
	expect(text).toMatch(/opened since JumpWay started or the last reset and (are )?still open/);
	expect(text).not.toMatch(/open right now/);
});

test('a host explains its latency as an aggregate: the last dial of the most recently active endpoint and the dial-weighted average, while a rule keeps the plain definition', async () => {
	// bastion.example is dialed by office (hop 2) and mirror (hop 1). Endpoint A took 10 ms and
	// has newer traffic; endpoint B took 90 ms with older activity: the host shows A's 10 ms.
	const [office, mirror] = snapshot.rules!;
	Object.assign(office.forward![1].urls![0].stats, { latency_ms: 10, avg_latency_ms: 10 });
	Object.assign(mirror.forward![0].urls![0].stats, { latency_ms: 90, avg_latency_ms: 90 });
	await render('#/hosts');
	const bastion = rows('main article[data-host]')[1];
	expect(bastion.dataset.host).toBe('bastion.example');
	expect(compact(bastion.querySelector('[data-latency] dd'))).toBe('10.0 ms / 42.0 ms');
	let text = helpText('About Latency', bastion);
	expect(text).toMatch(/^Latency: /);
	expect(text).toContain('most recently active endpoint');
	expect(text).toMatch(/weighted by successful dials/);
	expect(text).toContain('not a ping');
	// The endpoint bands inside the expansion carry no help of their own.
	click(button('Expand: bastion.example', bastion)!);
	expect(helpNames(detailsOf(button('Collapse: bastion.example', bastion)!))).toEqual([]);
	// The page help does not call the last value weighted either.
	expect(helpText('About Proxy Servers')).toMatch(
		/average latency is weighted by successful dials/
	);
	switchLanguage('中文');
	text = helpText('延迟说明', bastion);
	expect(text).toContain('最近有活动');
	expect(text).toContain('按成功建连次数加权');
	expect(text).toContain('不是 ping');
	expect(helpText('代理服务器说明')).toContain('平均延迟按成功建连次数加权');

	// A rule's latency is its own last successful dial and average: the plain definition.
	switchLanguage('English');
	click(target.querySelector('nav a[href="#/stats"]')!);
	await settle();
	text = helpText('About Latency', rows()[0]);
	expect(text).toBe(
		'Latency: how long the last successful dial took / the average over all successful dials. Connection setup time, not a ping.'
	);
	expect(text).not.toContain('endpoint');
});

test('the failures cell pairs failed with attempted dials and explains both numbers in both languages; compact bands carry the pair without help', async () => {
	await render('#/stats');
	const office = rows()[0];
	const cell = office.querySelector('[data-failures]')!;
	expect(compact(cell.querySelector('dt'))).toBe('Failures Failed / attempted');
	expect(compact(cell.querySelector('dd'))).toBe('2 / 118');
	expect(Array.from(cell.querySelectorAll('dd span')).map(compact)).toEqual(['2', '118']);
	let text = helpText('About Failures', office);
	expect(text).toMatch(/^Failures: /);
	expect(text).toContain('did not connect');
	expect(text).toContain('all dial attempts');
	switchLanguage('中文');
	expect(compact(cell.querySelector('dt'))).toBe('失败 失败 / 尝试');
	text = helpText('失败说明', office);
	expect(text).toContain('未能建连的尝试次数');
	expect(text).toContain('全部建连尝试次数');
	switchLanguage('English');
	// A URL band inside the expansion shows the same pair, without a help tip.
	click(button('Expand: office', office)!);
	const url = detailsOf(button('Collapse: office', office)!).querySelectorAll('[data-url]')[1];
	expect(compact(url.querySelector('[data-failures] dt'))).toBe('Failures Failed / attempted');
	expect(compact(url.querySelector('[data-failures] dd'))).toBe('1 / 3');
	expect(url.querySelector('[data-failures] [data-help]')).toBeNull();
});
