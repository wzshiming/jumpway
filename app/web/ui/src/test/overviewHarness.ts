// Shared helpers for the overview tests (src/routes/overview-*.test.ts). Each test file keeps its
// own state (the mounted target, the stub's rules and calls) and passes getters for it here.
import { flushSync } from 'svelte';
import { vi } from 'vitest';
import { snapshotFixture, summaryOf } from '../../e2e/fixtures/api';
import { SAVED_PREFIX } from '../lib/api';
import { sumStats } from '../lib/hosts';
import { list } from '../lib/list';
import type { ModeName, Rule, Snapshot, Status } from '../lib/types';

export interface Call {
	method: string;
	url: string;
	body: unknown;
}

// What the method-aware in-memory /apis stub reads and writes; read anew on every request.
export interface ApiState {
	rules: Rule[];
	// What GET /apis/configs/status answers; the fixture unless a test replaces it.
	runtime: Status;
	// What GET /apis/stats answers, and GET /apis/stats/summary the totals of; tests mutate it
	// between polls.
	snapshot: Snapshot;
	calls: Call[];
	// `${method} ${url}` → 400 text. A "saved, but " text still applies the mutation first.
	fail: Map<string, string>;
	// `${method} ${url}` whose answer waits for the promise; like a slow server, the answer (and a
	// mutation) is fixed when the request arrives.
	delay: Map<string, Promise<void>>;
	// URLs whose PUT is applied but whose answer is lost on the way back.
	lost: Set<string>;
}

export const json = (body: unknown) =>
	new Response(JSON.stringify(body), {
		status: 200,
		headers: { 'Content-Type': 'application/json' }
	});
const text = (status: number, body: string) => new Response(body, { status });

export function stubOverviewApi(state: () => ApiState) {
	vi.stubGlobal(
		'fetch',
		vi.fn(async (url: string, init?: RequestInit) => {
			const { rules, runtime, snapshot, calls, fail, delay, lost } = state();
			const method = init?.method ?? 'GET';
			const body: unknown = init?.body ? JSON.parse(String(init.body)) : undefined;
			calls.push({ method, url, body });
			const respond = (): Response => {
				const injected = fail.get(`${method} ${url}`);
				if (injected !== undefined && !injected.startsWith(SAVED_PREFIX))
					return text(400, injected);
				const answer = () => {
					if (lost.has(url)) throw new TypeError('Failed to fetch');
					return injected === undefined ? json(null) : text(400, injected);
				};
				if (url === '/apis/configs/status') return json(runtime);
				if (url === '/apis/stats') return json(snapshot);
				if (url === '/apis/stats/summary') return json(summaryOf(snapshot));
				if (url === '/apis/configs/rules') return json(rules);
				// The modes and the language change as JumpWay changes them, for the next status.
				const mode = /^\/apis\/configs\/modes\/([^/]+)$/.exec(url);
				if (mode && method === 'PUT') {
					selectMode(runtime, mode[1] as ModeName, (body as { rule: string }).rule);
					return answer();
				}
				if (url === '/apis/configs/language' && method === 'PUT') {
					const setting = (body as { language: string }).language;
					if (runtime.language)
						runtime.language = {
							...runtime.language,
							setting: setting || undefined,
							current: setting || runtime.language.system
						};
					return answer();
				}
				const match = /^\/apis\/configs\/rules\/([^/]+)$/.exec(url);
				if (!match) return text(404, 'not found');
				const name = decodeURIComponent(match[1]);
				const index = rules.findIndex((entry) => entry.name === name);
				if (index < 0) return text(400, `rule ${JSON.stringify(name)} not found`);
				if (method === 'GET') return json(rules[index]);
				if (method === 'PUT') rules[index] = body as Rule;
				else if (method === 'DELETE') rules.splice(index, 1);
				return answer();
			};
			const held = delay.get(`${method} ${url}`);
			delay.delete(`${method} ${url}`);
			const response = respond();
			if (held) await held;
			return response;
		})
	);
}

// Runs mode from rule in runtime, as JumpWay does: TUN and TPROXY turn each other off.
export function selectMode(runtime: Status, mode: ModeName, rule: string) {
	const modes = runtime.modes;
	if (!modes) return;
	const key = mode === 'system-proxy' ? 'system_proxy' : mode;
	modes[key] = { ...modes[key], rule: rule || undefined };
	const other = mode === 'tun' ? 'tproxy' : mode === 'tproxy' ? 'tun' : null;
	if (other && rule) modes[other] = { ...modes[other], rule: undefined };
}

export const settle = () => vi.advanceTimersByTimeAsync(0);
export const poll = () => vi.advanceTimersByTimeAsync(1_000);

export function callCounters(calls: () => Call[]) {
	return {
		requested: (entry: string) =>
			calls().filter((call) => `${call.method} ${call.url}` === entry).length,
		// POST /apis/geo only reads locations.
		writes: () => calls().filter((call) => call.method !== 'GET' && call.url !== '/apis/geo')
	};
}

export const click = (element: Element | null | undefined) => {
	if (!element) throw new Error('missing element');
	element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
	flushSync();
};

export const compact = (element: Element | null | undefined) =>
	element?.textContent?.replace(/\s+/g, ' ').trim() ?? null;

// Queries on the mounted overview; `root` is read on every call, so a remount is followed.
export function overviewQueries(root: () => HTMLElement) {
	const cards = () => Array.from(root().querySelectorAll<HTMLElement>('main article'));
	const card = (name: string) => {
		const found = cards().find(
			(element) => element.querySelector('a')?.textContent?.trim() === name
		);
		if (!found) throw new Error('missing card ' + name);
		return found;
	};
	const confirmDialog = () => root().querySelector<HTMLDialogElement>('dialog[open][data-confirm]');
	return {
		cards,
		card,
		names: () => cards().map((element) => element.querySelector('a')?.textContent?.trim()),
		toggle: (name: string) => card(name).querySelector<HTMLInputElement>('[role="switch"]')!,
		deleteButton: (name: string) =>
			card(name).querySelector<HTMLButtonElement>('footer button[aria-label="Delete"]')!,
		confirmDialog,
		answer: (index: 0 | 1) => click(confirmDialog()!.querySelectorAll('button')[index]),
		kpi: (name: string) => root().querySelector(`[data-kpi="${name}"]`)?.textContent?.trim(),
		chip: (name: string) => card(name).querySelector('[data-state]')?.getAttribute('data-state'),
		toastTexts: (role: string) =>
			Array.from(root().querySelectorAll(`[aria-label="Notifications"] [role="${role}"]`)).map(
				(element) => element.querySelector('p')?.textContent?.trim()
			),
		pageHeader: () => root().querySelector('main h1')!.closest('header')!,
		breadcrumb: () => root().querySelector('main nav[aria-label="Breadcrumb"] a'),
		grid: () => root().querySelector<HTMLElement>('main section[aria-label="Rules"] > div')!,
		peersOf: (name: string) =>
			Array.from(card(name).querySelectorAll('[data-virtual-peers] a')).map((link) => [
				link.textContent?.trim(),
				link.getAttribute('href')
			]),
		ruleStates: () => compact(root().querySelector('[data-kpi="rule-states"]')),
		connectionsTotal: () => compact(root().querySelector('[data-kpi="connections-total"]')),
		sinceSpans: () =>
			Array.from(root().querySelectorAll<HTMLElement>('[data-kpi="connections-total"] time')),
		tooltipText: () => root().querySelector('#tooltip')?.textContent ?? null,
		// The rate line beside the KPI: a sibling of the `<dl>` inside the same tile.
		kpiTrend: () => root().querySelector<SVGSVGElement>('[data-kpi="rate"] ~ svg[data-sparkline]'),
		captureRows: (name: string) =>
			Array.from(card(name).querySelectorAll('[data-capture] dt')).map((term) => [
				compact(term),
				compact(term.nextElementSibling)
			])
	};
}

export const aggregateTotal = () =>
	sumStats(list(snapshotFixture.rules).map((rule) => rule.stats)).total;

export const loadingAnnounced = (root: ParentNode) =>
	Array.from(root.querySelectorAll('.sr-only')).some(
		(element) => element.textContent?.trim() === 'Loading...'
	);

export const polylines = (svg: Element | null | undefined) =>
	Array.from(svg?.querySelectorAll('polyline') ?? []).map((line) =>
		line
			.getAttribute('points')!
			.split(' ')
			.map((point) => point.split(',').map(Number) as [number, number])
	);

export const TUN_HELP =
	"TUN: a virtual network interface that sends this machine's TCP and UDP traffic through the rule's exit chain.";
export const TPROXY_HELP =
	"TPROXY: the system packet filter (pf, iptables or WinDivert, named here) sends this machine's TCP, UDP and DNS through the rule's exit chain.";
