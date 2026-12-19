import { flushSync, mount } from 'svelte';
import { vi } from 'vitest';
import {
	listsFixture,
	routingFixture,
	rulesFixture,
	snapshotFixture,
	statusFixture,
	summaryOf,
	webUIFixture
} from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { SAVED_PREFIX } from '../lib/api';
import { toasts } from '../lib/toast.svelte';
import type { Address, DNS, Lists, Protocol, Rule } from '../lib/types';
import { fieldsOf, layoutFor } from '../lib/urlBuilder';

// Shared pieces of the rule editor tests: the whole app mounted in jsdom against a
// method-aware in-memory /apis stub. Each test file keeps its own `let` state and hooks;
// the helpers below read that state through the getters the file hands them.

// What a legacy proxy rule serves; the editor always spells it out.
export const LEGACY: Protocol[] = [
	{ type: 'http' },
	{ type: 'socks5' },
	{ type: 'socks4' },
	{ type: 'ssh' }
];

export interface Call {
	method: string;
	url: string;
	body: unknown;
}

export interface ApiState {
	rules: Rule[];
	// The configured web UI address; the status fixture reports the bound one.
	webUI: Address;
	// The lists of the configuration, for the routing of a rule to match by; the fixture's unless set.
	lists?: Lists;
	calls: Call[];
	// `${method} ${url}` → 400 text. A "saved, but " text still applies the mutation first.
	fail: Map<string, string>;
	// `${method} ${url}` whose next answer waits for the promise; its body is fixed when the request arrives.
	delay: Map<string, Promise<void>>;
	// The DNS GET /dns reads, the rules choose from; none when absent.
	dns?: DNS;
}

const json = (body: unknown) =>
	new Response(JSON.stringify(body), {
		status: 200,
		headers: { 'Content-Type': 'application/json' }
	});
const text = (status: number, body: string) => new Response(body, { status });

// The state every test starts from.
export function freshApi(): ApiState {
	return {
		rules: structuredClone(rulesFixture),
		webUI: structuredClone(webUIFixture),
		calls: [],
		fail: new Map(),
		delay: new Map()
	};
}

// Answers fetch from the state `state` returns at the time of each request.
export function stubFetch(state: () => ApiState) {
	vi.stubGlobal(
		'fetch',
		vi.fn(async (url: string, init?: RequestInit) => {
			const method = init?.method ?? 'GET';
			const body: unknown = init?.body ? JSON.parse(String(init.body)) : undefined;
			state().calls.push({ method, url, body });
			const { delay } = state();
			const held = delay.get(`${method} ${url}`);
			delay.delete(`${method} ${url}`);
			if (held) await held;
			const { rules, webUI, fail } = state();
			const injected = fail.get(`${method} ${url}`);
			if (injected !== undefined && !injected.startsWith(SAVED_PREFIX)) return text(400, injected);
			const answer = () => (injected === undefined ? json(null) : text(400, injected));
			if (url === '/apis/configs/status') return json(statusFixture);
			if (url === '/apis/configs/web-ui') return json(webUI);
			if (url === '/apis/configs/dns') return json(state().dns ?? {});
			if (url === '/apis/stats') return json(snapshotFixture);
			if (url === '/apis/stats/summary') return json(summaryOf(snapshotFixture));
			if (url === '/apis/configs/routing') return json(routingFixture);
			if (url === '/apis/configs/lists') return json(state().lists ?? listsFixture);
			const rule = body as Rule;
			if (url === '/apis/configs/rules') {
				if (method === 'GET') return json(rules);
				if (rules.some((entry) => entry.name === rule.name))
					return text(400, `rule ${JSON.stringify(rule.name)} already exists`);
				rules.push(rule);
				return answer();
			}
			const match = /^\/apis\/configs\/rules\/([^/]+)$/.exec(url);
			if (!match) return text(404, 'not found');
			const name = decodeURIComponent(match[1]);
			const index = rules.findIndex((entry) => entry.name === name);
			if (index < 0) return text(400, `rule ${JSON.stringify(name)} not found`);
			if (method === 'GET') return json(rules[index]);
			if (method === 'PUT') rules[index] = rule;
			else rules.splice(index, 1);
			return answer();
		})
	);
}

// What the stub has been asked, read from the calls `calls` returns.
export function callLog(calls: () => Call[]) {
	// POST /apis/geo only reads locations.
	const writes = () => calls().filter((call) => call.method !== 'GET' && call.url !== '/apis/geo');
	const requested = (entry: string) =>
		calls().filter((call) => `${call.method} ${call.url}` === entry).length;
	return { writes, requested };
}

export const settle = () => vi.advanceTimersByTimeAsync(0);

export const click = (element: Element | null | undefined) => {
	if (!element) throw new Error('missing element');
	element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
	flushSync();
};

export const choose = (element: HTMLInputElement) => {
	element.checked = true;
	element.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
};

export async function save() {
	document.dispatchEvent(
		new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true })
	);
	await settle();
}

export const RELOAD_FAILED =
	SAVED_PREFIX + 'reload failed: listen tcp 127.0.0.1:18097: bind: address already in use';

export const CIPHERS = fieldsOf(layoutFor('shadowsocks')!).find(
	(input) => input.name === 'encrypto'
)!.items!;
export const TYPES = ['http', 'socks5', 'socks4', 'ssh', 'ss'];

// Queries and inputs scoped to the mounted app, read from the element `root` returns.
export function rulesDom(root: () => HTMLElement) {
	const field = (id: string) => {
		const element = root().querySelector<HTMLInputElement>('#' + id);
		if (!element) throw new Error('missing field ' + id);
		return element;
	};

	const type = (id: string, value: string) => {
		const element = field(id);
		element.value = value;
		element.dispatchEvent(new Event('input', { bubbles: true }));
		flushSync();
	};

	const select = (id: string, value: string) => {
		const element = field(id);
		element.value = value;
		element.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
	};

	const toggle = (id: string, checked: boolean) => {
		const element = field(id);
		element.checked = checked;
		element.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
	};

	const button = (name: string, scope: ParentNode = root()) =>
		Array.from(scope.querySelectorAll('button')).find(
			(element) =>
				element.textContent?.trim() === name || element.getAttribute('aria-label') === name
		);

	const form = () => root().querySelector<HTMLFormElement>('main form');
	const confirmDialog = () => root().querySelector<HTMLDialogElement>('dialog[open][data-confirm]');
	const badge = () => root().querySelector('main [role="status"]')?.textContent?.trim() ?? null;
	const inputs = () =>
		Object.fromEntries(
			Array.from(form()!.querySelectorAll<HTMLInputElement>('input[id]')).map((element) => [
				element.id,
				element.type === 'checkbox' || element.type === 'radio' ? element.checked : element.value
			])
		);
	// The map of the ways of the rule being edited, a row a place, read down as a connection
	// travels: the clients, the hops of the listen way, this machine, then the way out.
	const chain = () =>
		Array.from(root().querySelectorAll('main [data-way-map] .way-line > :not([data-gap])')).map(
			(row) => row.textContent!.replace(/\s+/g, ' ').trim()
		);

	const ruleNames = () =>
		Array.from(root().querySelectorAll('main article header a')).map((link) =>
			link.textContent?.trim()
		);

	// Virtual endpoints: Address | Virtual segments on the listen and target sides.
	const kind = (side: 'listen' | 'target', value: 'address' | 'virtual') =>
		root().querySelector<HTMLInputElement>(`input[name="${side}-kind"][value="${value}"]`)!;
	const peers = () =>
		Array.from(root().querySelectorAll('main [data-virtual-peers] a')).map((link) => [
			link.textContent?.trim(),
			link.getAttribute('href')
		]);
	const peerText = () =>
		Array.from(root().querySelectorAll('main [data-virtual-peers]'))
			.map((node) => node.textContent!.replace(/\s+/g, ' ').trim())
			.join(' | ');
	const options = (id: string) =>
		Array.from(root().querySelectorAll<HTMLOptionElement>(`#${id} option`)).map(
			(option) => option.value
		);

	// Listen protocols: a checkbox per scheme, shared credentials, one custom row per checked scheme.
	const mode = (value: 'proxy' | 'forward') =>
		root().querySelector<HTMLInputElement>(`input[name="mode"][value="${value}"]`)!;
	const checkedTypes = () =>
		TYPES.filter((type) => root().querySelector<HTMLInputElement>(`#protocol-${type}`)?.checked);
	const group = (name: string) =>
		Array.from(form()!.querySelectorAll('fieldset')).find((element) => {
			const labelledBy = element.getAttribute('aria-labelledby');
			const label = labelledBy
				? document.getElementById(labelledBy)
				: element.querySelector(':scope > legend');
			return label?.textContent?.trim() === name;
		});
	const bands = () =>
		Array.from(form()!.querySelectorAll('.band > .band-title')).map((title) =>
			title.textContent?.trim()
		);

	const errorText = (id: string) => root().querySelector(`#${id}-error`)?.textContent ?? null;

	return {
		field,
		type,
		select,
		toggle,
		button,
		form,
		confirmDialog,
		badge,
		inputs,
		chain,
		ruleNames,
		kind,
		peers,
		peerText,
		options,
		mode,
		checkedTypes,
		group,
		bands,
		errorText
	};
}

export type MountedApp = ReturnType<typeof mount>;

// Mounts the app at `hash` in a fresh container and lets its first requests answer.
export async function mountApp(hash: string) {
	history.replaceState(null, '', '/' + hash);
	const target = document.body.appendChild(document.createElement('div'));
	const app: MountedApp = mount(App, { target });
	flushSync();
	await settle();
	return { target, app };
}

// Everything an afterEach resets besides the file's own app and container.
export function resetApp() {
	toasts.clear();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
	localStorage.clear();
	document.body.innerHTML = '';
	history.replaceState(null, '', '/');
}
