import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import {
	processesFixture,
	rulesFixture,
	snapshotFixture,
	statusFixture,
	summaryOf
} from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { PROCESSES_INTERVAL_MS } from '../lib/processes.svelte';
import { router } from '../lib/router.svelte';
import { toasts } from '../lib/toast.svelte';
import type { ProcessReport } from '../lib/types';

// The process network page mounted in jsdom against an in-memory /apis stub.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let report: ProcessReport;
let down: boolean;
let requests: number;

const json = (body: unknown) =>
	new Response(JSON.stringify(body), {
		status: 200,
		headers: { 'Content-Type': 'application/json' }
	});

beforeEach(() => {
	vi.useFakeTimers();
	report = structuredClone(processesFixture);
	down = false;
	requests = 0;
	vi.stubGlobal(
		'fetch',
		vi.fn(async (url: string) => {
			if (url === '/apis/processes') {
				requests++;
				if (down) throw new TypeError('Failed to fetch');
				return json(report);
			}
			if (url === '/apis/configs/status') return json(statusFixture);
			if (url === '/apis/configs/rules') return json(rulesFixture);
			if (url === '/apis/stats') return json(snapshotFixture);
			if (url === '/apis/stats/summary') return json(summaryOf(snapshotFixture));
			return new Response('not found', { status: 404 });
		})
	);
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	toasts.clear();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	document.body.innerHTML = '';
	history.replaceState(null, '', '/');
});

const settle = () => vi.advanceTimersByTimeAsync(0);
const compact = (element: Element | null | undefined) =>
	element?.textContent?.replace(/\s+/g, ' ').trim() ?? null;
const items = () => Array.from(target.querySelectorAll<HTMLElement>('main article[data-process]'));
const itemNames = () => items().map((item) => compact(item.querySelector('[data-process-name]')));
const item = (pid: number) =>
	target.querySelector<HTMLElement>(`main article[data-process="${pid}"]`)!;
const count = () => compact(target.querySelector('[data-process-count]'));

function change(element: HTMLInputElement | HTMLSelectElement, value: string) {
	element.value = value;
	element.dispatchEvent(new Event(element instanceof HTMLSelectElement ? 'change' : 'input'));
	flushSync();
}

async function render() {
	history.replaceState(null, '', '/#/processes');
	target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target });
	flushSync();
	await settle();
}

test('lists each process with its identity, route counts and the hidden-socket notice', async () => {
	await render();
	expect(target.querySelector('h1')?.textContent).toBe('Processes');
	expect(itemNames()).toEqual(['jumpway', 'curl', 'electron-app', 'nginx']);
	expect(count()).toBe('4 processes');

	const jumpway = item(4000);
	expect(jumpway.querySelector('[data-self]')?.textContent?.trim()).toBe('JumpWay');
	// Binary names that only repeat the process name are left out.
	expect(jumpway.querySelector('[data-exe]')).toBeNull();
	expect(item(4242).querySelector('[data-exe]')).toBeNull();
	expect(item(4242).querySelector('[data-self]')).toBeNull();

	const routeCounts = (pid: number) =>
		Array.from(item(pid).querySelectorAll<HTMLElement>('[data-route-count]')).map(
			(element) => element.dataset.routeCount + ' ' + compact(element)
		);
	expect(routeCounts(4000)).toEqual(['listen Listening 2', 'self JumpWay’s own 2']);
	expect(routeCounts(4242)).toEqual(['proxied Proxied 1']);
	expect(routeCounts(5100)).toEqual(['direct Direct 2', 'listen Listening 1']);
	// nginx has no exe or user to show.
	expect(item(300).querySelector('[data-exe]')).toBeNull();
	expect(item(300).querySelector('[data-user]')).toBeNull();

	const notice = target.querySelector('main [role="status"]');
	expect(compact(notice)).toContain('3 sockets belong to processes JumpWay cannot inspect.');

	report.unattributed = 0;
	await vi.advanceTimersByTimeAsync(PROCESSES_INTERVAL_MS);
	expect(target.querySelector('main [role="status"]')).toBeNull();
});

test('the header names only the binary; its full path shows when expanded', async () => {
	await render();
	const app = item(5100);
	expect(compact(app.querySelector('[data-exe]'))).toBe('Electron App Helper (Renderer)');
	expect(app.textContent).not.toContain('/Applications');
	expect(app.querySelector('[data-exe-full]')).toBeNull();
	app.querySelector<HTMLButtonElement>('[data-header-toggle]')!.click();
	flushSync();
	expect(compact(app.querySelector('[data-exe-full]'))).toBe(
		'/Applications/Electron App.app/Contents/Frameworks/Electron App Helper (Renderer).app/Contents/MacOS/Electron App Helper (Renderer)'
	);
	// No path, no facts.
	item(300).querySelector<HTMLButtonElement>('[data-header-toggle]')!.click();
	flushSync();
	expect(item(300).querySelector('[data-process-facts]')).toBeNull();
});

test('the route filter and the search narrow the list and say so', async () => {
	await render();
	const select = target.querySelector<HTMLSelectElement>('#processes-filter')!;
	expect(Array.from(select.options).map((option) => option.textContent?.trim())).toEqual([
		'All processes',
		'Bypassing JumpWay',
		'Using JumpWay',
		'Listening on ports'
	]);
	change(select, 'direct');
	expect(itemNames()).toEqual(['electron-app']);
	expect(count()).toBe('1 of 4 processes');

	change(select, '');
	const search = target.querySelector<HTMLInputElement>('main input[type="search"]')!;
	change(search, 'example.com');
	expect(itemNames()).toEqual(['curl']);
	change(select, 'direct');
	change(search, 'nothing matches this');
	expect(items()).toHaveLength(0);
	// Only the filters hide everything: one button clears the search and the route filter alike.
	const empty = target.querySelector<HTMLElement>('main [data-empty]')!;
	expect(empty.dataset.empty).toBe('filtered');
	expect(compact(empty)).toBe('No matches Clear filters');
	empty.querySelector('button')!.click();
	flushSync();
	expect(items()).toHaveLength(4);
	expect(search.value).toBe('');
	expect(select.value).toBe('');
	expect(target.querySelector('main [data-empty]')).toBeNull();
});

test('expanding a process lists its sockets, linking a proxied one to its rule; expansion survives polls', async () => {
	await render();
	const toggle = item(4242).querySelector<HTMLButtonElement>('[data-header-toggle]')!;
	expect(toggle.getAttribute('aria-expanded')).toBe('false');
	toggle.click();
	flushSync();
	expect(toggle.getAttribute('aria-expanded')).toBe('true');

	const details = () => document.getElementById(toggle.getAttribute('aria-controls')!)!;
	const sockets = () => Array.from(details().querySelectorAll<HTMLElement>('[data-socket]'));
	expect(sockets()).toHaveLength(1);
	const socket = sockets()[0];
	expect(socket.dataset.socket).toBe('proxied');
	expect(compact(socket.querySelector('[data-socket-addresses]'))).toBe(
		'127.0.0.1:50001 → 127.0.0.1:18097'
	);
	const rule = socket.querySelector<HTMLElement>('[data-socket-rule]')!;
	expect(rule.textContent?.trim()).toBe('via office');
	// The rule is the same chip as everywhere else: it opens the rule's card.
	const ref = rule.querySelector<HTMLAnchorElement>('a[data-rule-ref="office"]')!;
	expect(ref.getAttribute('href')).toBe('#/stats?rule=office');
	expect(ref.getAttribute('aria-haspopup')).toBe('dialog');
	expect(compact(socket.querySelector('[data-socket-target]'))).toBe('example.com:443');
	expect(compact(socket.querySelector('[data-socket-protocol]'))).toBe('TCP ESTABLISHED');
	expect(socket.querySelector('[data-socket-protocol] [data-network="tcp"]')).not.toBeNull();

	// A new socket arrives with the next scan; the item stays open and shows it.
	const curl = report.processes!.find((process) => process.pid === 4242)!;
	curl.counts.direct = 1;
	curl.sockets!.push({
		proto: 'tcp',
		family: 6,
		state: 'SYN_SENT',
		local: '[2001:db8::2]:50200',
		remote: '[2001:db8::1]:80',
		route: 'direct'
	});
	await vi.advanceTimersByTimeAsync(PROCESSES_INTERVAL_MS);
	expect(toggle.getAttribute('aria-expanded')).toBe('true');
	expect(sockets().map((element) => element.dataset.socket)).toEqual(['proxied', 'direct']);
	expect(compact(sockets()[1].querySelector('[data-socket-protocol]'))).toBe('TCP IPv6 SYN_SENT');
	expect(sockets()[1].querySelector('[data-socket-rule]')).toBeNull();
});

test('polls every two seconds while open, shows a failure with a retry, and stops when left', async () => {
	await render();
	expect(requests).toBe(1);
	await vi.advanceTimersByTimeAsync(PROCESSES_INTERVAL_MS - 1);
	expect(requests).toBe(1);
	await vi.advanceTimersByTimeAsync(1);
	expect(requests).toBe(2);

	down = true;
	await vi.advanceTimersByTimeAsync(PROCESSES_INTERVAL_MS);
	const alert = target.querySelector('main section [role="alert"]');
	expect(compact(alert)).toContain('Cannot reach JumpWay.');
	// The last good answer stays listed under the error.
	expect(items()).toHaveLength(4);

	down = false;
	const retry = Array.from(alert!.querySelectorAll('button')).find(
		(button) => button.textContent?.trim() === 'Retry'
	)!;
	retry.click();
	await settle();
	expect(target.querySelector('main section [role="alert"]')).toBeNull();

	await router.navigate('#/');
	flushSync();
	await settle();
	expect(target.querySelector('main article[data-process]')).toBeNull();
	const before = requests;
	await vi.advanceTimersByTimeAsync(PROCESSES_INTERVAL_MS * 3);
	expect(requests).toBe(before);
});
