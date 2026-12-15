import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import {
	defaultsFixture,
	dnsFixture,
	geoSourcesFixture,
	ipFixture,
	ipLocationFixture,
	noProxyFixture,
	rawFixture,
	routeFixture,
	snapshotFixture,
	statusFixture,
	tproxyFixture,
	tunFixture,
	udpFixture,
	webUIFixture
} from '../../e2e/fixtures/api';
import App from '../App.svelte';
import { SAVED_PREFIX } from '../lib/api';
import { moved } from '../lib/moved.svelte';
import { status } from '../lib/status.svelte';
import { toasts } from '../lib/toast.svelte';
import type {
	Address,
	Defaults,
	DNS,
	IP,
	IPLocation,
	NoProxy,
	RawConfig,
	Route,
	RouteQuery,
	TPROXY,
	TUN,
	UDP
} from '../lib/types';

// Settings (web UI address, no-proxy, IP, UDP, DNS, TUN and TPROXY) and Advanced YAML mounted in jsdom against a
// method-aware /apis stub. Like a real deployment, the status reports this page's own origin
// (jsdom serves it from localhost:3000) until a write moves the listener.

interface Call {
	method: string;
	url: string;
	body: unknown;
}

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let calls: Call[];
let webUI: Address;
let noProxy: NoProxy;
let ipLocation: IPLocation;
let udp: UDP;
let dns: DNS;
let ip: IP;
let tun: TUN;
let tproxy: TPROXY;
let route: Route;
let defaults: Defaults;
let raw: RawConfig;
let statusAddress: string;
let statusRunning: boolean;
// What GET /raw answers after a PUT; null echoes the written text.
let rawAfterSave: string | null;
// `${method} ${url}` → 400 text. A "saved, but " text still applies the write first.
let fail: Map<string, string>;
// `${method} ${url}` that fail at the network level.
let down: Set<string>;
// `${method} ${url}` whose write is applied but whose answer never arrives.
let lost: Set<string>;
// `${method} ${url}` whose next answer waits for the promise; its body is fixed when the request arrives.
let delay: Map<string, Promise<void>>;
// A PUT that changes the web UI address closes the old listener: status stops answering.
let stopOnMove: boolean;
// The new web UI listener fails to bind: like the tray, the status then names the configured
// address (port 0 included) with running false, and the PUT reports "saved, but".
let bindFails: boolean;

const json = (body: unknown) =>
	new Response(JSON.stringify(body), {
		status: 200,
		headers: { 'Content-Type': 'application/json' }
	});
const text = (status: number, body: string) => new Response(body, { status });

function respond(method: string, url: string, body: unknown): Response {
	const entry = `${method} ${url}`;
	const injected = fail.get(entry);
	if (injected !== undefined && !injected.startsWith(SAVED_PREFIX)) return text(400, injected);
	const answer = () => {
		if (lost.has(entry)) throw new TypeError('Failed to fetch');
		return injected === undefined ? json(null) : text(400, injected);
	};
	switch (url) {
		case '/apis/configs/status':
			return json({ ...statusFixture, address: statusAddress, running: statusRunning });
		case '/apis/stats':
			return json(snapshotFixture);
		case '/apis/configs/rules':
			return json([]);
		case '/apis/configs/web-ui':
			if (method === 'GET') return json(webUI);
			webUI = body as Address;
			if (bindFails) {
				statusAddress = (webUI.host || '127.0.0.1') + ':' + webUI.port;
				statusRunning = false;
				return text(
					400,
					SAVED_PREFIX + 'web_ui: listen tcp ' + statusAddress + ': bind: address already in use'
				);
			}
			statusAddress = webUI.port
				? (webUI.host || '127.0.0.1') + ':' + webUI.port
				: '127.0.0.1:43210';
			if (stopOnMove) down.add('GET /apis/configs/status');
			return answer();
		case '/apis/configs/no-proxy':
			if (method === 'GET') return json(noProxy);
			noProxy = body as NoProxy;
			return answer();
		case '/apis/configs/udp':
			if (method === 'GET') return json(udp);
			udp = body as UDP;
			return answer();
		case '/apis/configs/dns':
			if (method === 'GET') return json(dns);
			dns = body as DNS;
			return answer();
		case '/apis/configs/ip':
			if (method === 'GET') return json(ip);
			ip = body as IP;
			return answer();
		case '/apis/configs/tun':
			if (method === 'GET') return json(tun);
			tun = body as TUN;
			return answer();
		case '/apis/configs/defaults':
			return json(defaults);
		case '/apis/configs/tun/explain':
			if (injected !== undefined) return text(400, injected);
			return json({
				routes: ['0.0.0.0/1', '128.0.0.0/1'],
				process: {
					rules: ((body as TUN).rules ?? []).map((rule) => ({
						rule,
						action: rule.startsWith('pass') ? 'pass' : 'capture'
					})),
					sets: []
				}
			});
		case '/apis/configs/tproxy/explain':
			if (injected !== undefined) return text(400, injected);
			return json({
				backend: (body as TPROXY).backend ?? 'iptables',
				sockets: [
					{ network: 'tcp', port: 65001, families: ['IPv4', 'IPv6'] },
					{ network: 'udp', target: 53, port: 65002, families: ['IPv4'] }
				],
				rules: [
					{
						rule: { rule: 'udp->53', action: 'capture', network: 'udp', ports: ['53'] },
						networks: ['udp'],
						action: 'capture',
						port: 65002,
						families: ['IPv4']
					},
					{
						rule: { rule: 'pass->@office', action: 'pass', destinations: ['@office'] },
						networks: ['tcp', 'udp'],
						action: 'pass',
						families: ['IPv4', 'IPv6'],
						narrow: ['10.1.2.3/32']
					},
					{
						rule: { rule: 'tcp', action: 'capture', network: 'tcp' },
						networks: ['tcp'],
						action: 'capture',
						port: 65001,
						families: ['IPv4', 'IPv6']
					}
				],
				sets: [{ name: 'office', ipv4: ['10.0.0.0/8'], ipv6: [] }],
				process: [{ families: ['IPv4', 'IPv6'], rules: { rules: [], sets: [] } }],
				families: [
					{
						family: 'IPv4',
						system: [
							{ command: 'nft -f -', text: 'flush ruleset\n', shared: true },
							{ command: 'iptables-restore', text: '-A PREROUTING -j TPROXY\n' }
						]
					},
					{
						family: 'IPv6',
						system: [
							{ command: 'nft -f -', text: 'flush ruleset\n', shared: true },
							{ command: 'ip6tables-restore', text: '-A PREROUTING -j TPROXY6\n' }
						]
					}
				]
			});
		case '/apis/configs/tproxy':
			if (method === 'GET') return json(tproxy);
			tproxy = body as TPROXY;
			return answer();
		case '/apis/configs/route':
			if (method === 'GET') return json(route);
			route = body as Route;
			return answer();
		case '/apis/configs/route/decide': {
			if (injected !== undefined) return text(400, injected);
			const query = body as RouteQuery;
			const rules = query.route?.rules ?? [];
			const index = rules.findIndex((rule) => rule.startsWith('direct'));
			return json(
				index < 0
					? { index: -1, outbound: 'proxy', via: ['socks5://user:secret@proxy.example:1080'] }
					: {
							index,
							route: rules[index],
							outbound: 'direct',
							domain: query.address.split(':')[0],
							addrs: ['203.0.113.7', '198.51.100.9'],
							addr: '198.51.100.9',
							country: 'CN'
						}
			);
		}
		case '/apis/configs/ip-location':
			if (method === 'GET') return json(ipLocation);
			ipLocation = body as IPLocation;
			return answer();
		case '/apis/geo/sources':
			return json(geoSourcesFixture);
		case '/apis/configs/raw':
			if (method === 'GET') return json(raw);
			raw = { yaml: rawAfterSave ?? (body as RawConfig).yaml };
			return answer();
	}
	return text(404, 'not found');
}

function stubApi() {
	calls = [];
	webUI = structuredClone(webUIFixture);
	noProxy = structuredClone(noProxyFixture);
	ipLocation = structuredClone(ipLocationFixture);
	udp = structuredClone(udpFixture);
	dns = structuredClone(dnsFixture);
	ip = structuredClone(ipFixture);
	tun = structuredClone(tunFixture);
	tproxy = structuredClone(tproxyFixture);
	route = structuredClone(routeFixture);
	defaults = structuredClone(defaultsFixture);
	raw = structuredClone(rawFixture);
	statusAddress = location.host;
	statusRunning = true;
	rawAfterSave = null;
	fail = new Map();
	down = new Set();
	lost = new Set();
	delay = new Map();
	stopOnMove = false;
	bindFails = false;
	vi.stubGlobal(
		'fetch',
		vi.fn(async (url: string, init?: RequestInit) => {
			const method = init?.method ?? 'GET';
			const body: unknown = init?.body ? JSON.parse(String(init.body)) : undefined;
			calls.push({ method, url, body });
			if (down.has(`${method} ${url}`)) throw new TypeError('Failed to fetch');
			const held = delay.get(`${method} ${url}`);
			delay.delete(`${method} ${url}`);
			// Fixed now: a slow answer still describes the state at the time of the request.
			const response = respond(method, url, body);
			if (held) await held;
			return response;
		})
	);
}

const settle = () => vi.advanceTimersByTimeAsync(0);
// POST /apis/geo only reads locations.
const writes = () => calls.filter((call) => call.method !== 'GET' && call.url !== '/apis/geo');
const requested = (entry: string) =>
	calls.filter((call) => `${call.method} ${call.url}` === entry).length;

const click = (element: Element | null | undefined) => {
	if (!element) throw new Error('missing element');
	element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
	flushSync();
};

const field = (id: string) => {
	const element = target.querySelector<HTMLInputElement | HTMLTextAreaElement>('#' + id);
	if (!element) throw new Error('missing field ' + id);
	return element;
};

const type = (id: string, value: string) => {
	const element = field(id);
	element.value = value;
	element.dispatchEvent(new Event('input', { bubbles: true }));
	flushSync();
};

const button = (name: string, root: ParentNode = target) =>
	Array.from(root.querySelectorAll('button')).find(
		(element) => element.textContent?.trim() === name || element.getAttribute('aria-label') === name
	);

const addressForm = () => target.querySelector('form[aria-labelledby="web-ui-heading"]')!;
const bypassForm = () => target.querySelector('form[aria-labelledby="no-proxy-heading"]')!;
const ipForm = () => target.querySelector('form[aria-labelledby="ip-heading"]')!;
const udpForm = () => target.querySelector('form[aria-labelledby="udp-heading"]')!;
const dnsForm = () => target.querySelector('form[aria-labelledby="dns-heading"]')!;
const tunForm = () => target.querySelector('form[aria-labelledby="tun-heading"]')!;
const tproxyForm = () => target.querySelector('form[aria-labelledby="tproxy-heading"]')!;
const routeForm = () =>
	target.querySelector<HTMLElement>('form[aria-labelledby="routing-heading"]')!;
const resetButtons = (root: ParentNode) =>
	Array.from(root.querySelectorAll('[data-reset]')).map((node) => node.getAttribute('aria-label'));
const badge = (root: ParentNode) =>
	root.querySelector('[role="status"]')?.textContent?.trim() ?? null;
const alerts = () =>
	Array.from(target.querySelectorAll('main [role="alert"]')).map((node) =>
		node.textContent!.replace(/\s+/g, ' ').trim()
	);
const notice = () => target.querySelector('main [role="alert"]');
const confirmDialog = () =>
	target.querySelector<HTMLDialogElement>('dialog[open][aria-describedby="confirm-message"]');
const yamlForm = () => target.querySelector('main form')!;

const MOVED = 'The web UI has moved to 127.0.0.1:1099';
const UNKNOWN =
	'Saved. The listen address changed. Open the address shown in the tray status item.';
const UNCONFIRMED =
	"Saved, but the web UI is not confirmed running. The Web UI may have stopped. Use the tray's Edit Config to check ~/.jumpway/config.yaml, then Reload Config to restart it.";
const UNCONFIRMED_AT = UNCONFIRMED + ' Not confirmed: 127.0.0.1:1099';

async function render(hash: string) {
	history.replaceState(null, '', '/' + hash);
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

async function shortcut() {
	document.dispatchEvent(
		new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true })
	);
	await settle();
}

const unloadArmed = () => {
	const event = new Event('beforeunload', { cancelable: true });
	window.dispatchEvent(event);
	return event.defaultPrevented;
};

beforeEach(() => {
	vi.useFakeTimers();
	stubApi();
});

afterEach(() => {
	teardown();
	toasts.clear();
	moved.clear();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
	localStorage.clear();
	document.body.innerHTML = '';
	history.replaceState(null, '', '/');
});

test('#/settings loads both resources; each form tracks and saves its own draft', async () => {
	await render('#/settings');
	expect(target.querySelector('h1')?.textContent).toBe('Web UI');
	expect(field('web-ui-host').value).toBe('127.0.0.1');
	expect(field('web-ui-port').value).toBe('1088');
	expect(field('no-proxy-list').value).toBe('localhost\n127.0.0.1\n10.0.0.0/8');
	expect(field('no-proxy-env').value).toBe('NO_PROXY\nno_proxy');
	expect(field('no-proxy-files').value).toBe('');
	expect(badge(addressForm())).toBeNull();
	expect(badge(bypassForm())).toBeNull();
	expect(unloadArmed()).toBe(false);

	// The address stays where this page is served from, so saving it must not announce a move.
	type('web-ui-host', '');
	type('web-ui-port', location.port);
	expect(badge(addressForm())).toBe('Unsaved changes');
	expect(badge(bypassForm())).toBeNull();
	type('no-proxy-list', ' example.test \r\n\n10.0.0.0/8\nlocalhost\n');
	type('no-proxy-files', '\n  \n');
	expect(badge(bypassForm())).toBe('Unsaved changes');
	expect(unloadArmed()).toBe(true);

	click(button('Save & Apply', bypassForm()));
	await settle();
	expect(writes()).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/no-proxy',
			body: {
				list: ['example.test', '10.0.0.0/8', 'localhost'],
				from_env: ['NO_PROXY', 'no_proxy'],
				from_file: []
			}
		}
	]);
	expect(badge(bypassForm())).toBeNull();
	expect(badge(addressForm())).toBe('Unsaved changes');
	expect(field('web-ui-host').value).toBe('');
	expect(field('web-ui-port').value).toBe(location.port);
	// The DOM keeps the raw draft (CRLF normalised); only the request body is cleaned.
	expect(field('no-proxy-list').value).toBe(' example.test \n\n10.0.0.0/8\nlocalhost\n');
	expect(toasts.list.map((toast) => toast.message)).toEqual(['Saved and applied.']);
	expect(requested('GET /apis/configs/status')).toBe(2);

	// Ctrl+S saves the form that has the focus.
	field('web-ui-host').focus();
	await shortcut();
	expect(writes().map((call) => `${call.method} ${call.url}`)).toEqual([
		'PUT /apis/configs/no-proxy',
		'PUT /apis/configs/web-ui'
	]);
	expect(writes()[1].body).toEqual({ host: '', port: Number(location.port) });
	expect(badge(addressForm())).toBeNull();
	expect(alerts()).toEqual([]);
	expect(unloadArmed()).toBe(false);
	expect(requested('GET /apis/configs/web-ui')).toBe(1);
	expect(requested('GET /apis/configs/no-proxy')).toBe(1);

	// Nothing focused and nothing dirty: the shortcut writes nothing.
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	expect(writes()).toHaveLength(2);
});

test('each settings form is a section of its own: a sidebar entry with its own address, titled by its name; a section with unsaved edits is marked there', async () => {
	await render('#/settings');
	const entries = () =>
		Array.from(target.querySelectorAll<HTMLAnchorElement>('nav [data-nav-section]'));
	const entry = (key: string) =>
		target.querySelector<HTMLAnchorElement>(`nav [data-nav-section="${key}"]`)!;
	const panel = (key: string) =>
		target.querySelector<HTMLElement>(`[data-settings-panel="${key}"]`)!;
	const current = () =>
		entries()
			.filter((link) => link.getAttribute('aria-current') === 'page')
			.map((link) => link.dataset.navSection);
	const open = async (key: string) => {
		click(entry(key));
		await settle();
	};
	expect(entries().map((link) => link.textContent?.trim())).toEqual([
		'Web UI',
		'IP',
		'No proxy',
		'Routing',
		'UDP',
		'DNS',
		'TUN',
		'TPROXY',
		'IP location'
	]);
	// #/settings opens the first section; every section holds one form and stays mounted.
	expect(current()).toEqual(['web-ui']);
	expect(panel('web-ui').hidden).toBe(false);
	expect(panel('web-ui').querySelectorAll('form')).toHaveLength(1);
	expect(panel('web-ui').querySelector('#web-ui-host')).not.toBeNull();
	expect(panel('ip-location').hidden).toBe(true);
	expect(panel('ip-location').querySelector('[data-ip-location]')).not.toBeNull();
	expect(panel('ip').querySelector('#ip-family')).not.toBeNull();
	expect(panel('udp').contains(udpForm())).toBe(true);
	expect(panel('tun').contains(tunForm())).toBe(true);
	// A section is named by its form's heading, which the page header shows instead, with what it
	// is for behind the question mark.
	expect(panel('tun').getAttribute('aria-labelledby')).toBe('tun-heading');
	expect(panel('tun').querySelector('legend')?.className).toBe('sr-only');

	await open('no-proxy');
	expect(location.hash).toBe('#/settings/no-proxy');
	expect(current()).toEqual(['no-proxy']);
	expect(document.title).toBe('No proxy \u00b7 JumpWay');
	expect(target.querySelector('h1')?.textContent).toBe('No proxy');
	expect(target.querySelector('main h1 + [data-help]')?.getAttribute('aria-label')).toContain(
		'No proxy'
	);
	expect(panel('web-ui').hidden).toBe(true);
	expect(panel('no-proxy').hidden).toBe(false);

	// Moving between sections keeps the drafts and asks nothing; the sidebar marks the edited one.
	type('no-proxy-env', 'NO_PROXY');
	expect(entry('no-proxy').textContent).toContain('(Unsaved changes)');
	expect(entry('web-ui').textContent).not.toContain('Unsaved');
	await open('tproxy');
	expect(current()).toEqual(['tproxy']);
	expect(field('no-proxy-env').value).toBe('NO_PROXY');
	expect(entry('no-proxy').textContent).toContain('(Unsaved changes)');

	// An unfocused Ctrl+S that saves a form in another section shows that section first.
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	await settle();
	expect(current()).toEqual(['no-proxy']);
	expect(writes().map((call) => `${call.method} ${call.url}`)).toEqual([
		'PUT /apis/configs/no-proxy'
	]);
	expect(entry('no-proxy').textContent).not.toContain('Unsaved');
});

const compact = (element: Element | null | undefined) =>
	element?.textContent?.replace(/\s+/g, ' ').trim() ?? null;

test('UDP, DNS, TUN and TPROXY say when they follow an IP settings that keeps one family', async () => {
	ip = { disable_ipv6: true } as IP;
	await render('#/settings/dns');
	const notes = () =>
		Array.from(target.querySelectorAll<HTMLElement>('[data-family-note]')).map(
			(note) => note.closest<HTMLElement>('[data-settings-panel]')!.dataset.settingsPanel
		);
	expect(notes()).toEqual(['udp', 'dns', 'tun', 'tproxy']);
	const note = target.querySelector<HTMLElement>('[data-settings-panel="dns"] [data-family-note]')!;
	expect(compact(note)).toBe('Only IPv4 is used here, following the IP settings.');
	expect(note.querySelector('a')?.getAttribute('href')).toBe('#/settings/ip');
});

test('every save area is the same control: iconed Save & Apply submit, page actions as plain buttons; a write in flight spins without changing the caption', async () => {
	const actions = (root: ParentNode) => {
		const bar = root.querySelector<HTMLElement>('[data-form-actions]');
		if (!bar) throw new Error('missing form actions');
		const primary = bar.querySelector<HTMLButtonElement>('button[type="submit"]')!;
		return {
			sticky: bar.className.includes('sticky'),
			caption: primary.textContent?.trim(),
			icon: primary.querySelector('svg') !== null,
			disabled: primary.disabled,
			busy: primary.getAttribute('aria-busy'),
			spinner: primary.querySelector('[data-spinner]') !== null,
			others: Array.from(
				bar.querySelectorAll<HTMLButtonElement>('button:not([type="submit"])')
			).map((element) => [element.textContent?.trim(), element.type])
		};
	};
	const idle = {
		sticky: false,
		caption: 'Save & Apply',
		icon: true,
		disabled: false,
		busy: null,
		spinner: false,
		others: []
	};
	await render('#/settings');
	expect(actions(addressForm())).toEqual(idle);
	expect(actions(bypassForm())).toEqual(idle);

	// While one form writes, its button shows the spinner in place of the icon and the other
	// form is merely disabled.
	type('web-ui-host', '');
	type('web-ui-port', location.port);
	let release!: () => void;
	delay.set(
		'PUT /apis/configs/web-ui',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(actions(addressForm())).toEqual({
		...idle,
		disabled: true,
		busy: 'true',
		spinner: true
	});
	expect(actions(bypassForm())).toEqual({ ...idle, disabled: true });
	release();
	await settle();
	expect(actions(addressForm())).toEqual(idle);
	expect(actions(bypassForm())).toEqual(idle);

	teardown();
	await render('#/yaml');
	expect(actions(yamlForm())).toEqual({
		...idle,
		sticky: true,
		others: [['Reload from disk', 'button']]
	});
});

test('port 70000 is rejected before any request; an unfocused Ctrl+S saves the only dirty form', async () => {
	await render('#/settings');
	type('web-ui-port', '70000');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(field('web-ui-port').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('web-ui-port'));
	expect(target.querySelector('#web-ui-port-error')?.textContent).toBe(
		'Port must be a whole number between 0 and 65535.'
	);
	type('web-ui-port', '1088');
	expect(target.querySelector('#web-ui-port-error')).toBeNull();
	expect(badge(addressForm())).toBeNull();

	type('no-proxy-env', 'NO_PROXY');
	(document.activeElement as HTMLElement | null)?.blur();
	expect(document.activeElement).toBe(document.body);
	await shortcut();
	expect(writes().map((call) => `${call.method} ${call.url}`)).toEqual([
		'PUT /apis/configs/no-proxy'
	]);
	expect((writes()[0].body as NoProxy).from_env).toEqual(['NO_PROXY']);
});

test('UDP: stored settings load into their own form, which validates the idle, saves alone and is the only dirty form an unfocused Ctrl+S saves', async () => {
	udp = { nat: 'symmetric', idle: 120 };
	await render('#/settings');
	const mode = target.querySelector<HTMLSelectElement>('#udp-mode')!;
	const nat = target.querySelector<HTMLSelectElement>('#udp-nat')!;
	expect(mode.value).toBe('');
	expect(nat.value).toBe('symmetric');
	expect(field('udp-idle').value).toBe('120');
	expect(badge(udpForm())).toBeNull();
	expect(udpForm().getAttribute('aria-describedby')).toBe('udp-heading-help');

	type('udp-idle', 'x');
	expect(badge(udpForm())).toBe('Unsaved changes');
	expect(badge(dnsForm())).toBeNull();
	expect(unloadArmed()).toBe(true);
	click(button('Save & Apply', udpForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(field('udp-idle').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('udp-idle'));

	type('udp-idle', '');
	mode.value = 'direct';
	mode.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/udp', body: { mode: 'direct', nat: 'symmetric' } }
	]);
	expect(udp).toEqual({ mode: 'direct', nat: 'symmetric' });
	expect(badge(udpForm())).toBeNull();
	expect(unloadArmed()).toBe(false);
});

test('DNS: stored settings load into their own form, which validates, saves alone and is the only dirty form an unfocused Ctrl+S saves', async () => {
	dns = { servers: ['1.1.1.1:53', 'tls://dns.google'], rule: 'office', idle: 30 };
	await render('#/settings');
	const via = target.querySelector<HTMLSelectElement>('#dns-via')!;
	expect(target.querySelector('#dns-mode')).toBeNull();
	expect(field('dns-servers').value).toBe('1.1.1.1:53\ntls://dns.google');
	expect(via.value).toBe('rule:office');
	// The proxy rules, after the rule carrying the capture and this machine.
	expect([...via.options].map((option) => option.value).slice(0, 3)).toEqual([
		'',
		'direct',
		'rule:office'
	]);
	expect(field('dns-idle').value).toBe('30');
	expect(resetButtons(dnsForm())).toEqual([
		'Reset DNS servers to its default',
		'Reset Ask through to its default',
		'Reset DNS timeout (s) to its default'
	]);
	expect(badge(dnsForm())).toBeNull();
	expect(dnsForm().getAttribute('aria-describedby')).toBe('dns-heading-help');

	type('dns-servers', '1.1.1.1:53\nnonsense');
	expect(badge(dnsForm())).toBe('Unsaved changes');
	expect(badge(bypassForm())).toBeNull();
	expect(unloadArmed()).toBe(true);
	click(button('Save & Apply', dnsForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(field('dns-servers').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('dns-servers'));

	type('dns-servers', 'udp://8.8.8.8\ntls://dns.google');
	via.value = 'direct';
	via.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	expect(target.querySelector('#dns-servers-error')).toBeNull();
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	const want = { servers: ['udp://8.8.8.8', 'tls://dns.google'], direct: true, idle: 30 };
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/dns', body: want }]);
	expect(dns).toEqual(want);
	expect(badge(dnsForm())).toBeNull();
	expect(unloadArmed()).toBe(false);
});

test('DNS: the mode udp of an earlier configuration is explained and kept until a setting changes', async () => {
	dns = { mode: 'udp' };
	await render('#/settings');
	expect(dnsForm().textContent).toContain('JumpWay leaves the DNS queries alone');
	type('dns-servers', '8.8.8.8:53');
	expect(dnsForm().textContent).not.toContain('JumpWay leaves the DNS queries alone');
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	expect(dns).toEqual({ servers: ['8.8.8.8:53'] });
});

test('IP: the stored family loads into its own form, which saves alone the flag disabling the other family', async () => {
	ip = { disable_ipv6: true };
	await render('#/settings');
	const family = target.querySelector<HTMLSelectElement>('#ip-family')!;
	expect(family.value).toBe('ipv4');
	expect(resetButtons(ipForm())).toEqual(['Reset IP families to its default']);
	expect(badge(ipForm())).toBeNull();
	expect(ipForm().getAttribute('aria-describedby')).toBe('ip-heading-help');

	family.value = 'ipv6';
	family.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	expect(badge(ipForm())).toBe('Unsaved changes');
	expect(badge(dnsForm())).toBeNull();
	expect(unloadArmed()).toBe(true);
	click(button('Save & Apply', ipForm()));
	await settle();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/ip', body: { disable_ipv4: true } }
	]);
	expect(ip).toEqual({ disable_ipv4: true });
	expect(badge(ipForm())).toBeNull();
	expect(unloadArmed()).toBe(false);

	click(button('Reset IP families to its default', ipForm()));
	await settle();
	expect(family.value).toBe('');
	click(button('Save & Apply', ipForm()));
	await settle();
	expect(ip).toEqual({});
});

test('unset fields show the defaults GET /defaults reports; a changed field offers a reset that brings the default back and leaves the form clean', async () => {
	await render('#/settings');
	expect(field('tun-name').value).toBe('jumpway');
	expect(field('tun-addresses').value).toBe('198.18.0.1/30\nfd00:6a77:7761::1/64');
	expect(field('tun-mtu').value).toBe('1500');
	expect(field('udp-idle').value).toBe('60');
	expect(field('dns-idle').value).toBe('10');
	expect(target.querySelector<HTMLSelectElement>('#tproxy-backend')!.value).toBe('iptables');
	expect(
		target.querySelectorAll(
			'[data-settings-panel="traffic"] [data-reset], [data-settings-panel="capture"] [data-reset]'
		)
	).toHaveLength(0);

	type('tun-mtu', '1400');
	expect(resetButtons(tunForm())).toEqual(['Reset MTU to its default']);
	expect(badge(tunForm())).toBe('Unsaved changes');
	click(button('Reset MTU to its default', tunForm()));
	await settle();
	expect(field('tun-mtu').value).toBe('1500');
	expect(document.activeElement).toBe(field('tun-mtu'));
	expect(resetButtons(tunForm())).toEqual([]);
	expect(badge(tunForm())).toBeNull();

	// The default typed back is no change either, and saving leaves it unset.
	type('tun-name', 'jw');
	click(button('Save & Apply', tunForm()));
	await settle();
	type('tun-name', 'jumpway');
	click(button('Save & Apply', tunForm()));
	await settle();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/tun', body: { name: 'jw' } },
		{ method: 'PUT', url: '/apis/configs/tun', body: {} }
	]);
	expect(tun).toEqual({});
});

test("TUN: stored settings load into their own form, which validates the MTU and the sets, saves alone and shows the server's errors", async () => {
	tun = {
		name: 'utun9',
		addresses: ['10.99.0.1/24'],
		mtu: 1400,
		sets: { office: ['10.8.0.0/16'] }
	};
	await render('#/settings');
	expect(field('tun-name').value).toBe('utun9');
	expect(field('tun-addresses').value).toBe('10.99.0.1/24');
	expect(field('tun-mtu').value).toBe('1400');
	// Unset rules show their defaults.
	expect(field('tun-rules').value).toBe(
		'pass->100.64.0.0/10,fd7a:115c:a1e0::/48,@no_proxy\ntcp\nudp'
	);
	expect(field('tun-sets').value).toBe('office = 10.8.0.0/16');
	expect(target.querySelector<HTMLSelectElement>('#tun-strict-routes')!.value).toBe('');
	expect(badge(tunForm())).toBeNull();
	expect(tunForm().getAttribute('aria-describedby')).toBe('tun-heading-help');

	type('tun-mtu', '576');
	expect(badge(tunForm())).toBe('Unsaved changes');
	expect(badge(tproxyForm())).toBeNull();
	expect(unloadArmed()).toBe(true);
	click(button('Save & Apply', tunForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(field('tun-mtu').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('tun-mtu'));

	type('tun-mtu', '');
	type('tun-sets', 'office');
	click(button('Save & Apply', tunForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(field('tun-sets').getAttribute('aria-invalid')).toBe('true');

	type('tun-sets', 'office = 10.8.0.0/16');
	type('tun-rules', ' pass->@office \n\ntcp\nudp\n');
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	expect(writes()).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/tun',
			body: {
				name: 'utun9',
				addresses: ['10.99.0.1/24'],
				rules: ['pass->@office', 'tcp', 'udp'],
				sets: { office: ['10.8.0.0/16'] }
			}
		}
	]);
	expect(badge(tunForm())).toBeNull();
	expect(unloadArmed()).toBe(false);

	// The rules differ from the defaults; resetting them brings the defaults back.
	expect(resetButtons(tunForm())).toContain('Reset Rules to its default');
	click(button('Reset Rules to its default', tunForm()));
	await settle();
	expect(field('tun-rules').value).toBe(
		'pass->100.64.0.0/10,fd7a:115c:a1e0::/48,@no_proxy\ntcp\nudp'
	);

	fail.set('PUT /apis/configs/tun', 'tun.rules: no rule captures or rejects any traffic');
	type('tun-rules', 'pass->@office');
	click(button('Save & Apply', tunForm()));
	await settle();
	expect(
		alerts().some((alert) => alert.includes('tun.rules: no rule captures or rejects any traffic'))
	).toBe(true);
	expect(badge(tunForm())).toBe('Unsaved changes');
});

test('TPROXY: stored settings load into their own form, which validates the sets and saves alone', async () => {
	tproxy = { backend: 'pf', sets: { office: ['10.8.0.0/16'] } };
	await render('#/settings');
	const backend = target.querySelector<HTMLSelectElement>('#tproxy-backend')!;
	expect(backend.value).toBe('pf');
	// Unset rules show the defaults.
	expect(field('tproxy-rules').value).toBe(
		'udp->53\ntcp->53\npass->@reserved,@local,@no_proxy\npass:udp->67..68,137..138,1900,5353,41641\ntcp\nudp'
	);
	expect(field('tproxy-sets').value).toBe('office = 10.8.0.0/16');
	expect(badge(tproxyForm())).toBeNull();
	expect(tproxyForm().getAttribute('aria-describedby')).toBe('tproxy-heading-help');

	type('tproxy-sets', 'office');
	expect(badge(tproxyForm())).toBe('Unsaved changes');
	expect(badge(tunForm())).toBeNull();
	click(button('Save & Apply', tproxyForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(field('tproxy-sets').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('tproxy-sets'));

	type('tproxy-sets', 'office = 10.8.0.0/16, 192.0.2.10');
	type('tproxy-rules', 'udp->53\npass->@reserved,@local,@no_proxy,@office\ntcp\nudp');
	// The backend differs from this machine's, so it can be reset to it, and is then not sent.
	expect(resetButtons(tproxyForm())).toEqual([
		'Reset Backend to its default',
		'Reset Rules to its default',
		'Reset Sets to its default'
	]);
	click(button('Reset Backend to its default', tproxyForm()));
	await settle();
	expect(backend.value).toBe('iptables');
	expect(document.activeElement).toBe(backend);
	click(button('Save & Apply', tproxyForm()));
	await settle();
	const saved = {
		rules: ['udp->53', 'pass->@reserved,@local,@no_proxy,@office', 'tcp', 'udp'],
		sets: { office: ['10.8.0.0/16', '192.0.2.10'] }
	};
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/tproxy', body: saved }]);
	expect(tproxy).toEqual(saved);
	expect(badge(tproxyForm())).toBeNull();
});

test('Routing: stored routes, sets and outbounds load into their own form, which checks the outbounds, saves alone and checks a destination without saving', async () => {
	route = {
		rules: ['direct->@office', 'office->*.corp.example.com'],
		sets: { office: ['10.8.0.0/16'] },
		outbounds: {
			office: { rule: 'office-vpn' },
			jp: { way: [{ lb: ['socks5://jp.example.com:1080', 'socks5://jp2.example.com:1080'] }] }
		}
	};
	await render('#/settings/routing');
	const form = routeForm();
	expect(target.querySelector('h1')?.textContent).toBe('Routing');
	expect(field('route-rules').value).toBe('direct->@office\noffice->*.corp.example.com');
	expect(field('route-sets').value).toBe('office = 10.8.0.0/16');
	// Outbounds are listed by name; a rule's outbound keeps the rule it names even when it is not listed.
	expect(
		Array.from(form.querySelectorAll('[data-outbound]')).map((row) =>
			row.getAttribute('data-outbound')
		)
	).toEqual(['jp', 'office']);
	const rows = () => Array.from(form.querySelectorAll<HTMLElement>('[data-outbound]'));
	const control = <T extends Element>(row: HTMLElement, suffix: string) =>
		row.querySelector<T>(`[id$="-${suffix}"]`)!;
	expect(control<HTMLTextAreaElement>(rows()[0], 'target').value).toBe(
		'socks5://jp.example.com:1080|socks5://jp2.example.com:1080'
	);
	expect(control<HTMLSelectElement>(rows()[1], 'target').value).toBe('office-vpn');
	expect(target.querySelector<HTMLInputElement>('#route-resolve-domains')!.checked).toBe(true);
	expect(badge(form)).toBeNull();

	// A new outbound without a proxy rule to name takes a way of its own; its name and way are checked first.
	click(button('Add outbound', form));
	await settle();
	const added = rows()[2];
	expect(control<HTMLSelectElement>(added, 'kind').value).toBe('way');
	expect(document.activeElement).toBe(control(added, 'name'));
	expect(badge(form)).toBe('Unsaved changes');
	type(control<HTMLInputElement>(added, 'name').id, 'direct');
	click(button('Save & Apply', form));
	await settle();
	expect(writes()).toEqual([]);
	expect(added.textContent).toContain('proxy, direct and reject are taken.');
	expect(added.textContent).toContain('Enter at least one hop.');
	expect(document.activeElement).toBe(control(added, 'name'));

	type(control<HTMLInputElement>(added, 'name').id, 'us');
	type(control<HTMLTextAreaElement>(added, 'target').id, 'ssh://user@us.example.com:22\n');
	type('route-rules', 'direct->@office\n\nus<-192.168.1.50\noffice->*.corp.example.com');
	click(target.querySelector<HTMLInputElement>('#route-resolve-domains')!);
	click(button('Save & Apply', form));
	await settle();
	const saved: Route = {
		rules: ['direct->@office', 'us<-192.168.1.50', 'office->*.corp.example.com'],
		sets: { office: ['10.8.0.0/16'] },
		outbounds: {
			jp: { way: [{ lb: ['socks5://jp.example.com:1080', 'socks5://jp2.example.com:1080'] }] },
			office: { rule: 'office-vpn' },
			us: { way: [{ lb: ['ssh://user@us.example.com:22'] }] }
		},
		resolve_domains: false
	};
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/route', body: saved }]);
	expect(badge(form)).toBeNull();

	// A destination is checked against the draft, unsaved edits included; Enter checks rather than saves.
	type('route-rules', 'reject:udp->443\ndirect->geo:cn');
	type('route-check-address', 'www.example.cn:443');
	field('route-check-address').dispatchEvent(
		new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
	);
	await settle();
	const decides = writes().filter((call) => call.url === '/apis/configs/route/decide');
	expect(decides).toHaveLength(1);
	expect(writes().filter((call) => call.method === 'PUT')).toHaveLength(1);
	expect((decides[0].body as RouteQuery).address).toBe('www.example.cn:443');
	expect((decides[0].body as RouteQuery).route?.rules).toEqual([
		'reject:udp->443',
		'direct->geo:cn'
	]);
	const decision = form.querySelector('[data-route-decision]')!;
	expect(decision.getAttribute('data-route-decision')).toBe('direct');
	expect(
		decision.querySelector('[data-route-matched]')?.textContent?.replace(/\s+/g, ' ').trim()
	).toBe('#2 direct->geo:cn');
	expect(decision.querySelector('[data-route-location]')?.textContent?.trim()).toBe('CN');
	expect(form.querySelector('[data-explain-stale]')).toBeNull();
	type('route-check-address', 'www.example.cn:80');
	expect(form.querySelector('[data-explain-stale]')).not.toBeNull();

	// None matches: the rule's own way, whose proxies are shown without their credentials.
	type('route-rules', 'proxy');
	click(button('Check', form));
	await settle();
	expect(form.querySelector('[data-route-decision]')?.getAttribute('data-route-decision')).toBe(
		'proxy'
	);
	expect(form.querySelector('[data-route-via]')?.textContent).not.toContain('secret');
	// An empty destination is marked before any request.
	type('route-check-address', '');
	const before = calls.length;
	click(button('Check', form));
	await settle();
	expect(calls.length).toBe(before);
	expect(field('route-check-address').getAttribute('aria-invalid')).toBe('true');
});

test('a changed port shows a persistent moved link keeping ?lang= and the hash; status failures do not replace it', async () => {
	await render('?lang=en#/settings');
	stopOnMove = true;
	type('web-ui-port', '1099');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/web-ui', body: { host: '127.0.0.1', port: 1099 } }
	]);
	expect(badge(addressForm())).toBeNull();
	expect(toasts.list.map((toast) => toast.message)).toEqual(['Saved and applied.']);
	expect(alerts()).toEqual(['The web UI has moved to 127.0.0.1:1099']);
	const link = notice()!.querySelector('a')!;
	expect(link.getAttribute('href')).toBe('http://127.0.0.1:1099/?lang=en#/settings');
	expect(target.querySelector('main')?.textContent).not.toContain('Cannot reach JumpWay.');

	// The old listener is gone: polls keep failing (the first one backed off to 20 s), the notice
	// stays and no generic banner replaces it.
	await vi.advanceTimersByTimeAsync(20_000);
	expect(requested('GET /apis/configs/status')).toBeGreaterThanOrEqual(3);
	expect(alerts()).toEqual(['The web UI has moved to 127.0.0.1:1099']);
	expect(target.querySelector('[data-state="unknown"]')).not.toBeNull();

	click(target.querySelector('nav a[href="#/yaml"]'));
	await settle();
	expect(location.hash).toBe('#/yaml');
	expect(alerts()).toEqual(['The web UI has moved to 127.0.0.1:1099']);
});

test('port 0 takes the new address from the status reply, or reports it unknown when none arrives', async () => {
	await render('#/settings');
	type('web-ui-port', '0');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(writes()[0].body).toEqual({ host: '127.0.0.1', port: 0 });
	expect(alerts()).toEqual(['The web UI has moved to 127.0.0.1:43210']);
	expect(notice()!.querySelector('a')?.getAttribute('href')).toBe(
		'http://127.0.0.1:43210/#/settings'
	);
	teardown();

	stubApi();
	stopOnMove = true;
	await render('#/settings');
	type('web-ui-port', '0');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(alerts()).toEqual([UNKNOWN]);
	expect(notice()!.querySelector('a')).toBeNull();
	expect(target.querySelector('main')?.textContent).not.toContain('Cannot reach JumpWay.');
});

test('a port whose bind fails is saved but never moved: the candidate stays unconfirmed while the listener is gone or stopped, and a running answer confirms it', async () => {
	await render('#/settings');
	bindFails = true;
	down.add('GET /apis/configs/status');
	type('web-ui-port', '1099');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(writes()[0].body).toEqual({ host: '127.0.0.1', port: 1099 });
	expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([
		['warning', 'saved, but web_ui: listen tcp 127.0.0.1:1099: bind: address already in use']
	]);
	expect(badge(addressForm())).toBeNull();
	// The reload failed and nothing answers: the requested address is a candidate, not a move.
	expect(alerts()).toEqual([UNCONFIRMED_AT]);
	const href = () => notice()!.querySelector('a')?.getAttribute('href');
	expect(href()).toBe('http://127.0.0.1:1099/#/settings');

	// A listener answers here again but reports the web UI stopped: still unconfirmed. The poll
	// after the refused refresh is backed off to 20 s.
	down.clear();
	await vi.advanceTimersByTimeAsync(20_000);
	expect(status.data).toMatchObject({ address: '127.0.0.1:1099', running: false });
	expect(alerts()).toEqual([UNCONFIRMED_AT]);
	expect(href()).toBe('http://127.0.0.1:1099/#/settings');

	// Fixed from the tray: the web UI runs at the requested address.
	statusRunning = true;
	await vi.advanceTimersByTimeAsync(10_000);
	expect(alerts()).toEqual([MOVED]);
	expect(href()).toBe('http://127.0.0.1:1099/#/settings');
});

test('a status answer reporting the web UI stopped demotes a moved claim to unconfirmed; a running one restores it', async () => {
	await render('#/settings');
	stopOnMove = true;
	type('web-ui-port', '1099');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(alerts()).toEqual([MOVED]);

	down.clear();
	statusRunning = false;
	// The poll after the refused refresh is backed off to 20 s.
	await vi.advanceTimersByTimeAsync(20_000);
	expect(alerts()).toEqual([UNCONFIRMED_AT]);
	expect(notice()!.querySelector('a')?.getAttribute('href')).toBe(
		'http://127.0.0.1:1099/#/settings'
	);

	statusRunning = true;
	await vi.advanceTimersByTimeAsync(10_000);
	expect(alerts()).toEqual([MOVED]);
});

test('port 0 whose bind fails is saved but unconfirmed, never linked as :0; the notice clears once a listener answers here again', async () => {
	await render('#/settings');
	bindFails = true;
	type('web-ui-port', '0');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(writes()[0].body).toEqual({ host: '127.0.0.1', port: 0 });
	expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([
		['warning', 'saved, but web_ui: listen tcp 127.0.0.1:0: bind: address already in use']
	]);
	expect(badge(addressForm())).toBeNull();
	expect(alerts()).toEqual([UNCONFIRMED]);
	expect(notice()!.querySelector('a')).toBeNull();
	expect(target.querySelector('main a[href*=":0/"]')).toBeNull();

	// The polls keep answering the unbound address; nothing to link to yet.
	await vi.advanceTimersByTimeAsync(10_000);
	expect(alerts()).toEqual([UNCONFIRMED]);
	expect(target.querySelector('main a[href*=":0/"]')).toBeNull();

	// Fixed from the tray: the listener is back on this origin.
	statusAddress = location.host;
	statusRunning = true;
	await vi.advanceTimersByTimeAsync(10_000);
	expect(alerts()).toEqual([]);
});

test('a host the URL parser would repair into another site is never linked, whatever the backend does with it', async () => {
	await render('#/settings');
	type('web-ui-host', '//other.example');
	type('web-ui-port', '1099');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(writes()[0].body).toEqual({ host: '//other.example', port: 1099 });
	expect(alerts()).toEqual([UNKNOWN]);
	expect(target.querySelector('main a[href*="other.example"]')).toBeNull();
	expect(notice()!.querySelector('a')).toBeNull();
});

test('no-proxy: an ordinary 400 keeps the draft dirty; "saved, but" marks it clean with a warning', async () => {
	await render('#/settings');
	fail.set('PUT /apis/configs/no-proxy', 'no_proxy.list[0] "bad host" is not a host or CIDR');
	type('no-proxy-list', 'bad host');
	click(button('Save & Apply', bypassForm()));
	await settle();
	expect(requested('PUT /apis/configs/no-proxy')).toBe(1);
	expect(badge(bypassForm())).toBe('Unsaved changes');
	expect(bypassForm().querySelector('[role="alert"]')?.textContent).toContain(
		'"bad host" is not a host or CIDR'
	);
	expect(field('no-proxy-list').value).toBe('bad host');
	expect(toasts.list).toEqual([]);

	fail.set('PUT /apis/configs/no-proxy', SAVED_PREFIX + 'reload failed: dns lookup timed out');
	click(button('Save & Apply', bypassForm()));
	await settle();
	expect(requested('PUT /apis/configs/no-proxy')).toBe(2);
	expect(badge(bypassForm())).toBeNull();
	expect(bypassForm().querySelector('[role="alert"]')).toBeNull();
	expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([
		['warning', 'saved, but reload failed: dns lookup timed out']
	]);
	expect(noProxy.list).toEqual(['bad host']);
});

test('a network failure never claims saved: the address draft stays dirty and a candidate link says where the page may be', async () => {
	await render('#/settings');
	down.add('PUT /apis/configs/web-ui');
	type('web-ui-port', '1099');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(requested('PUT /apis/configs/web-ui')).toBe(1);
	expect(toasts.list).toEqual([]);
	expect(badge(addressForm())).toBe('Unsaved changes');
	expect(field('web-ui-port').value).toBe('1099');
	expect(alerts()).toEqual([
		'The request did not complete. The change may or may not have been applied. If it was applied, the web UI is now at 127.0.0.1:1099'
	]);
	expect(notice()!.querySelector('a')?.getAttribute('href')).toBe(
		'http://127.0.0.1:1099/#/settings'
	);

	// The old listener answers the next poll, so the write did not move anything.
	await vi.advanceTimersByTimeAsync(10_000);
	expect(alerts()).toEqual([]);
	expect(badge(addressForm())).toBe('Unsaved changes');

	down.clear();
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(requested('PUT /apis/configs/web-ui')).toBe(2);
	expect(badge(addressForm())).toBeNull();
	expect(alerts()).toEqual(['The web UI has moved to 127.0.0.1:1099']);
});

test('a status answer requested before the write cannot dismiss the candidate link, even when it arrives after the lost answer', async () => {
	let release!: () => void;
	delay.set('GET /apis/configs/status', new Promise<void>((resolve) => (release = resolve)));
	await render('#/settings');
	expect(requested('GET /apis/configs/status')).toBe(1);
	expect(status.loading).toBe(true);

	// The write lands and closes the old listener, but its answer is lost on the way back.
	stopOnMove = true;
	lost.add('PUT /apis/configs/web-ui');
	type('web-ui-port', '1099');
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(webUI).toEqual({ host: '127.0.0.1', port: 1099 });
	expect(badge(addressForm())).toBe('Unsaved changes');
	const maybe =
		'The request did not complete. The change may or may not have been applied. If it was applied, the web UI is now at 127.0.0.1:1099';
	expect(alerts()).toEqual([maybe]);
	const href = () => notice()!.querySelector('a')?.getAttribute('href');
	expect(href()).toBe('http://127.0.0.1:1099/#/settings');

	// The poll that started before the save answers now: it only describes the old listener.
	release();
	await settle();
	expect(status.loading).toBe(false);
	expect(status.data?.address).toBe(location.host);
	expect(alerts()).toEqual([maybe]);
	expect(href()).toBe('http://127.0.0.1:1099/#/settings');

	// Later polls fail: the old listener is gone, and the link is the only way to the new one.
	await vi.advanceTimersByTimeAsync(10_000);
	expect(requested('GET /apis/configs/status')).toBe(2);
	expect(alerts()[0]).toBe(maybe);
	expect(href()).toBe('http://127.0.0.1:1099/#/settings');
});

test('a no-proxy write without an answer keeps the draft and says so in the form', async () => {
	await render('#/settings');
	down.add('PUT /apis/configs/no-proxy');
	type('no-proxy-files', '/etc/no_proxy.txt');
	click(button('Save & Apply', bypassForm()));
	await settle();
	expect(toasts.list).toEqual([]);
	expect(badge(bypassForm())).toBe('Unsaved changes');
	expect(bypassForm().querySelector('[role="alert"]')?.textContent).toContain(
		'The request did not complete. The change may or may not have been applied.'
	);
	expect(field('no-proxy-files').value).toBe('/etc/no_proxy.txt');
});

test('dirty settings ask before in-app navigation and keep the draft when cancelled', async () => {
	await render('#/settings');
	type('web-ui-host', '0.0.0.0');
	click(target.querySelector('nav a[href="#/yaml"]'));
	await settle();
	const question = confirmDialog()!;
	expect(question.textContent).toContain('Discard unsaved changes?');
	click(question.querySelectorAll('button')[0]);
	await settle();
	expect(location.hash).toBe('#/settings');
	expect(field('web-ui-host').value).toBe('0.0.0.0');
	expect(writes()).toEqual([]);
});

test('#/yaml shows the file verbatim; Ctrl+S PUTs the text, adopts the re-read and clears the badge', async () => {
	await render('#/yaml');
	expect(target.querySelector('h1')?.textContent).toBe('Config File');
	const source = field('yaml-source') as HTMLTextAreaElement;
	expect(source.value).toBe(rawFixture.yaml);
	expect(source.getAttribute('spellcheck')).toBe('false');
	expect(badge(yamlForm())).toBeNull();
	expect(unloadArmed()).toBe(false);

	const edited = rawFixture.yaml + '# trailing note\n';
	rawAfterSave = edited.replace('port:   18097', 'port: 18097');
	type('yaml-source', edited);
	expect(badge(yamlForm())).toBe('Unsaved changes');
	expect(unloadArmed()).toBe(true);
	source.focus();
	await shortcut();
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/raw', body: { yaml: edited } }]);
	expect(requested('GET /apis/configs/raw')).toBe(2);
	expect(source.value).toBe(rawAfterSave);
	expect(badge(yamlForm())).toBeNull();
	expect(toasts.list.map((toast) => toast.message)).toEqual(['Saved and applied.']);
	expect(requested('GET /apis/configs/status')).toBe(2);
	expect(alerts()).toEqual([]);
});

test('YAML reload asks only when dirty; cancel keeps the draft without a request; confirm restores the file', async () => {
	await render('#/yaml');
	click(button('Reload from disk'));
	await settle();
	expect(confirmDialog()).toBeNull();
	expect(requested('GET /apis/configs/raw')).toBe(2);
	expect(toasts.list.map((toast) => toast.message)).toEqual(['Reloaded from disk.']);

	type('yaml-source', 'rules: []\n');
	click(button('Reload from disk'));
	await settle();
	const question = confirmDialog()!;
	expect(question.textContent).toContain('Reload from disk and discard unsaved changes?');
	click(question.querySelectorAll('button')[0]);
	await settle();
	expect(requested('GET /apis/configs/raw')).toBe(2);
	expect(field('yaml-source').value).toBe('rules: []\n');
	expect(badge(yamlForm())).toBe('Unsaved changes');

	click(button('Reload from disk'));
	await settle();
	click(confirmDialog()!.querySelectorAll('button')[1]);
	await settle();
	expect(requested('GET /apis/configs/raw')).toBe(3);
	expect(field('yaml-source').value).toBe(rawFixture.yaml);
	expect(badge(yamlForm())).toBeNull();
	expect(toasts.list.map((toast) => toast.message)).toEqual([
		'Reloaded from disk.',
		'Reloaded from disk.'
	]);
	expect(writes()).toEqual([]);
});

test('YAML: a 400 keeps the text dirty; "saved, but" cleans it with a warning; a failed re-read keeps the saved text clean', async () => {
	await render('#/yaml');
	fail.set('PUT /apis/configs/raw', 'yaml: line 3: mapping values are not allowed in this context');
	type('yaml-source', 'web_ui: [\n');
	click(button('Save & Apply'));
	await settle();
	expect(requested('PUT /apis/configs/raw')).toBe(1);
	expect(badge(yamlForm())).toBe('Unsaved changes');
	expect(alerts()[0]).toContain('yaml: line 3: mapping values are not allowed in this context');
	expect(field('yaml-source').value).toBe('web_ui: [\n');
	expect(toasts.list).toEqual([]);

	fail.set('PUT /apis/configs/raw', SAVED_PREFIX + 'reload failed: bind: address already in use');
	fail.set('GET /apis/configs/raw', 'store is locked');
	type('yaml-source', 'rules: []\n');
	click(button('Save & Apply'));
	await settle();
	expect(requested('PUT /apis/configs/raw')).toBe(2);
	expect(requested('GET /apis/configs/raw')).toBe(2);
	expect(badge(yamlForm())).toBeNull();
	expect(field('yaml-source').value).toBe('rules: []\n');
	expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([
		['warning', 'saved, but reload failed: bind: address already in use']
	]);
	expect(alerts()[0]).toContain('store is locked');
	expect(raw.yaml).toBe('rules: []\n');
});

test('a YAML write without an answer stays dirty and is not reported as saved', async () => {
	await render('#/yaml');
	down.add('PUT /apis/configs/raw');
	type('yaml-source', 'rules: []\n');
	click(button('Save & Apply'));
	await settle();
	expect(toasts.list).toEqual([]);
	expect(badge(yamlForm())).toBe('Unsaved changes');
	expect(alerts()[0]).toContain(
		'The request did not complete. The change may or may not have been applied.'
	);
	expect(field('yaml-source').value).toBe('rules: []\n');
});

test('a YAML save that moves web_ui links to the address the status reports and skips the re-read', async () => {
	await render('#/yaml');
	type('yaml-source', 'web_ui:\n  port: 1099\n');
	statusAddress = '0.0.0.0:1099';
	click(button('Save & Apply'));
	await settle();
	expect(requested('PUT /apis/configs/raw')).toBe(1);
	expect(requested('GET /apis/configs/raw')).toBe(1);
	expect(badge(yamlForm())).toBeNull();
	expect(alerts()).toEqual(['The web UI has moved to 0.0.0.0:1099']);
	expect(notice()!.querySelector('a')?.getAttribute('href')).toBe(
		`http://${location.hostname}:1099/#/yaml`
	);
});

const loadingAnnounced = (root: ParentNode) =>
	Array.from(root.querySelectorAll('.sr-only')).some(
		(element) => element.textContent?.trim() === 'Loading...'
	);
const skeletons = () => target.querySelectorAll('main [data-skeleton]');
const busyWrapper = () => target.querySelector<HTMLElement>('main [aria-busy="true"]');

test('the settings show field skeletons behind a busy wrapper until every read answers', async () => {
	let release!: () => void;
	delay.set(
		'GET /apis/configs/no-proxy',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await render('#/settings');
	expect(target.querySelector('main form')).toBeNull();
	const wrapper = busyWrapper();
	expect(wrapper).not.toBeNull();
	expect(loadingAnnounced(wrapper!)).toBe(true);
	const bars = Array.from(wrapper!.querySelectorAll('[data-skeleton]'));
	expect(bars.length).toBeGreaterThanOrEqual(4);
	expect(bars.every((bar) => bar.getAttribute('aria-hidden') === 'true')).toBe(true);
	expect(wrapper!.querySelectorAll('.band')).toHaveLength(1);
	release();
	await settle();
	expect(skeletons()).toHaveLength(0);
	expect(busyWrapper()).toBeNull();
	expect(loadingAnnounced(target)).toBe(false);
	expect(field('web-ui-host').value).toBe(webUIFixture.host);
	expect(target.querySelectorAll('main form')).toHaveLength(9);
});

test('the YAML page shows a label, a tall block and a button-sized block until the file answers', async () => {
	let release!: () => void;
	delay.set(
		'GET /apis/configs/raw',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await render('#/yaml');
	expect(target.querySelector('main form')).toBeNull();
	const wrapper = busyWrapper();
	expect(wrapper).not.toBeNull();
	expect(loadingAnnounced(wrapper!)).toBe(true);
	const bars = Array.from(wrapper!.querySelectorAll<HTMLElement>('[data-skeleton]'));
	expect(bars).toHaveLength(3);
	expect(bars.map((bar) => bar.classList.contains('w-full'))).toEqual([false, true, false]);
	expect(bars[1].className).toContain('min-h-[60vh]');
	release();
	await settle();
	expect(skeletons()).toHaveLength(0);
	expect(busyWrapper()).toBeNull();
	expect(field('yaml-source').value).toBe(rawFixture.yaml);
});

test('IP location: sources grouped by provider, defaults saved as empty fields, a custom interval kept', async () => {
	ipLocation = { update_interval: '36h' };
	await render('#/settings');
	const form = () => target.querySelector('form[aria-labelledby="ip-location-heading"]')!;
	const select = (id: string) => field(id) as unknown as HTMLSelectElement;
	const choose = (id: string, value: string) => {
		select(id).value = value;
		select(id).dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
	};
	const toggle = form().querySelector<HTMLInputElement>('input[role="switch"]')!;

	expect(form().querySelector('[data-cache-dir]')?.textContent?.trim()).toBe(
		'Stored in /home/alice/.jumpway/cache/iplocation'
	);
	expect(toggle.checked).toBe(true);
	expect(select('ip-location-country').value).toBe('sapics-geolite2-country');
	expect(select('ip-location-asn').value).toBe('sapics-origin-asn');
	expect(
		Array.from(select('ip-location-country').querySelectorAll('optgroup')).map((group) => [
			group.label,
			Array.from(group.querySelectorAll('option')).map((option) => option.textContent?.trim())
		])
	).toEqual([
		['iptoasn', ['iptoasn-ip2asn-country']],
		['sapics', ['sapics-dbip-city', 'sapics-geolite2-country (default)', 'sapics-server-country']],
		['tdulcet', ['tdulcet-geolite2-zh-cn-city']]
	]);
	expect(
		Array.from(select('ip-location-interval').options).map((option) => [
			option.value,
			option.textContent?.trim()
		])
	).toEqual([
		['', "Follow each database's schedule"],
		['6h', 'Every 6 hours'],
		['12h', 'Every 12 hours'],
		['24h', 'Daily'],
		['72h', 'Every 3 days'],
		['168h', 'Weekly'],
		['720h', 'Every 30 days'],
		['36h', '36h']
	]);
	expect(select('ip-location-interval').value).toBe('36h');
	expect(badge(form())).toBeNull();

	choose('ip-location-country', 'sapics-dbip-city');
	choose('ip-location-interval', '24h');
	expect(badge(form())).toBe('Unsaved changes');
	click(button('Save & Apply', form()));
	await settle();
	expect(writes()).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/ip-location',
			body: { country_source: 'sapics-dbip-city', update_interval: '24h' }
		}
	]);
	expect(badge(form())).toBeNull();

	// Back to the defaults, and turned off: the selects keep their values but are disabled.
	choose('ip-location-country', 'sapics-geolite2-country');
	choose('ip-location-interval', '');
	toggle.click();
	flushSync();
	expect(select('ip-location-asn').disabled).toBe(true);
	click(button('Save & Apply', form()));
	await settle();
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/ip-location',
		body: { disabled: true }
	});
});

test('TUN and TPROXY: the generated routes and system rules of the draft are explained without saving it, and marked stale once it changes', async () => {
	await render('#/settings');
	const tunSection = target.querySelector<HTMLElement>('[data-explain="tun-explain"]')!;
	type('tun-rules', 'pass->10.0.0.0/8\ntcp');
	click(button('Explain', tunSection));
	await settle();
	const tunExplain = calls.filter((call) => call.url === '/apis/configs/tun/explain');
	expect(tunExplain).toEqual([
		{
			method: 'POST',
			url: '/apis/configs/tun/explain',
			body: { rules: ['pass->10.0.0.0/8', 'tcp'] }
		}
	]);
	expect(requested('PUT /apis/configs/tun')).toBe(0);
	expect(tunSection.querySelector('h4')!.textContent).toContain('2 routes');
	expect(tunSection.querySelector('[data-explain-routes]')!.textContent).toBe(
		'0.0.0.0/1\n128.0.0.0/1'
	);
	const rows = [...tunSection.querySelectorAll('[data-process-rule]')].map((row) =>
		[...row.querySelectorAll('td')]
			.map((cell) => cell.textContent!.replace(/\s+/g, ' ').trim())
			.join(' | ')
	);
	expect(rows).toEqual([
		'1 | pass->10.0.0.0/8 | Direct | TCP and UDP',
		'2 | tcp | Through the way | TCP and UDP',
		'– | Anything else | Direct | No rule matches'
	]);
	expect(tunSection.querySelector('[data-explain-stale]')).toBeNull();
	type('tun-rules', 'udp');
	expect(tunSection.querySelector('[data-explain-stale]')).not.toBeNull();
	click(button('Explain again', tunSection));
	await settle();
	expect(tunSection.querySelector('[data-explain-stale]')).toBeNull();

	// A draft that does not read is marked as a save would mark it, and nothing is asked.
	type('tun-sets', 'office');
	click(button('Explain again', tunSection));
	await settle();
	expect(calls.filter((call) => call.url === '/apis/configs/tun/explain')).toHaveLength(2);
	expect(field('tun-sets').getAttribute('aria-invalid')).toBe('true');

	// The server's refusal shows in place of the explanation.
	type('tun-sets', '');
	fail.set('POST /apis/configs/tun/explain', 'tun.rules: no rule captures or rejects any traffic');
	click(button('Explain again', tunSection));
	await settle();
	expect(tunSection.querySelector('[role="alert"]')!.textContent).toContain(
		'no rule captures or rejects any traffic'
	);
	expect(tunSection.querySelector('[data-explain-routes]')).toBeNull();

	const tproxySection = target.querySelector<HTMLElement>('[data-explain="tproxy-explain"]')!;
	click(button('Explain', tproxySection));
	await settle();
	expect(tproxySection.textContent).toContain('Backend: iptables');
	expect(tproxySection.textContent).toContain('Families: IPv4, IPv6');
	// Both families are told once: a socket or rule of one family alone is marked with it.
	expect(tproxySection.querySelector('[data-explain-sockets]')!.textContent).toContain(
		'udp socket of the datagrams to port 53 on port 65002 IPv4 only'
	);
	// Each rule once, the packet filter's step beside JumpWay's; here JumpWay decides none.
	const ruleRows = [...tproxySection.querySelectorAll('[data-explain-rule]')].map((row) =>
		[...row.querySelectorAll('td')]
			.map((cell) => cell.textContent!.replace(/\s+/g, ' ').trim())
			.join(' | ')
	);
	expect(ruleRows).toEqual([
		'1 | udp->53 | UDP To JumpWay :65002 IPv4 only | – | Ports 53',
		'2 | pass->@office | TCP UDP Direct | – | To @office 1 narrower networks are passed by JumpWay, not the packet filter 10.1.2.3/32',
		'3 | tcp | TCP To JumpWay :65001 | – | ',
		'– | Anything else | Direct | – | No rule matches'
	]);
	// Each value in its usual form: networks are TCP/UDP chips, a set names its networks on hover,
	// and an address or network carries its address's tag.
	const office = tproxySection.querySelectorAll('[data-explain-rule]')[1];
	expect(
		[...office.querySelectorAll('[data-network]')].map((badge) =>
			badge.getAttribute('data-network')
		)
	).toEqual(['tcp', 'udp']);
	const set = office.querySelector<HTMLElement>('[data-match-set="office"]')!;
	set.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(target.querySelector('#tooltip')?.textContent).toBe('10.0.0.0/8');
	set.dispatchEvent(new Event('pointerleave'));
	const narrow = office.querySelector<HTMLElement>('[data-match-value="10.1.2.3/32"]')!;
	expect(narrow.textContent).toBe('10.1.2.3/32');
	expect(narrow.parentElement!.querySelector('button')?.getAttribute('aria-haspopup')).toBe(
		'dialog'
	);
	expect(
		[...tproxySection.querySelectorAll('[data-system-sets] [data-set-family]')].map((line) =>
			line.textContent!.replace(/\s+/g, ' ').trim()
		)
	).toEqual(['IPv4 10.0.0.0/8', 'IPv6 none']);
	expect(tproxySection.querySelectorAll('[data-explain-process]')).toHaveLength(0);
	expect(tproxySection.querySelector('[data-process-none]')!.textContent).toContain('None');
	// The commands are folded, one family at a time, the parts every family runs alike marked so.
	const commands = tproxySection.querySelector<HTMLDetailsElement>('[data-explain-commands]')!;
	expect(commands.open).toBe(false);
	expect(
		[...commands.querySelectorAll('[data-explain-system]')].map((part) => part.textContent)
	).toEqual(['flush ruleset\n', '-A PREROUTING -j TPROXY\n']);
	expect(commands.querySelectorAll('[data-part-shared]')).toHaveLength(1);
	click(button('IPv6', commands));
	await settle();
	expect(commands.querySelector('[data-explain-family]')!.getAttribute('data-explain-family')).toBe(
		'IPv6'
	);
	expect(
		[...commands.querySelectorAll('[data-explain-system]')].map((part) => part.textContent)
	).toEqual(['flush ruleset\n', '-A PREROUTING -j TPROXY6\n']);
	expect(requested('PUT /apis/configs/tproxy')).toBe(0);
});

test('the web UI address, the no-proxy lists and the IP location choices reset to their defaults too', async () => {
	await render('#/settings');
	// The fixture keeps the default address; its no-proxy list is its own.
	expect(resetButtons(addressForm())).toEqual([]);
	expect(resetButtons(bypassForm())).toEqual(['Reset Hosts / CIDRs to its default']);
	type('web-ui-port', '1099');
	expect(resetButtons(addressForm())).toEqual(['Reset Port to its default']);
	click(target.querySelector('#web-ui-port')!.closest('.min-w-0')!.querySelector('[data-reset]'));
	expect(field('web-ui-port').value).toBe('1088');
	await settle();
	expect(document.activeElement).toBe(field('web-ui-port'));
	expect(badge(addressForm())).toBeNull();

	click(bypassForm().querySelector('[data-reset]'));
	expect(field('no-proxy-list').value).toBe(
		['127.0.0.1', 'localhost', '192.168.0.0/16', '10.0.0.0/8', 'FE80::/64', '::1', 'FD00::/8'].join(
			'\n'
		)
	);
	expect(resetButtons(bypassForm())).toEqual([]);
	expect(badge(bypassForm())).toBe('Unsaved changes');

	const ipLocation = target.querySelector('[data-ip-location]')!;
	expect(resetButtons(ipLocation)).toEqual([]);
	const interval = target.querySelector<HTMLSelectElement>('#ip-location-interval')!;
	interval.value = '24h';
	interval.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	expect(resetButtons(ipLocation)).toEqual(['Reset Update interval to its default']);
	click(ipLocation.querySelector('[data-reset]'));
	expect(interval.value).toBe('');
	expect(resetButtons(ipLocation)).toEqual([]);
});
