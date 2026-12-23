import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, vi } from 'vitest';
import {
	defaultSettingsFixture,
	defaultsFixture,
	dnsFixture,
	geoSourcesFixture,
	ipFixture,
	ipLocationFixture,
	noProxyFixture,
	compatibilityFixture,
	privilegedFixture,
	rawFixture,
	snapshotFixture,
	summaryOf,
	statusFixture,
	systemHostsFixture,
	tproxyFixture,
	captureFixture,
	captureAssignFixture,
	shareFixture,
	tunFixture,
	udpFixture,
	listsFixture,
	listStatusFixture,
	routingFixture,
	fakeIPFixture,
	webUIFixture
} from '../../e2e/fixtures/api';
import { copyCommandsFixture } from '../../e2e/fixtures/copyCommands';
import App from '../App.svelte';
import { SAVED_PREFIX } from '../lib/api';
import { moved } from '../lib/moved.svelte';
import { toasts } from '../lib/toast.svelte';
import type {
	Address,
	Defaults,
	DefaultSettings,
	DNS,
	DNSChange,
	IP,
	IPLocation,
	Lists,
	ListStatus,
	NoProxy,
	SystemProxy,
	CompatibilityOption,
	PrivilegedStatus,
	RawConfig,
	Rule,
	StatusLanguage,
	StatusStartup,
	SystemHosts,
	TPROXY,
	Capture,
	CaptureAssign,
	TUN,
	UDP,
	FakeIP
} from '../lib/types';

// Settings (web UI address, no-proxy, IP, UDP, DNS, fake IP, TUN and TPROXY) and Advanced YAML mounted in jsdom against a
// method-aware /apis stub. Like a real deployment, the status reports this page's own origin
// (jsdom serves it from localhost:3000) until a write moves the listener.

export interface Call {
	method: string;
	url: string;
	body: unknown;
}

export interface SettingsState {
	target: HTMLElement;
	calls: Call[];
	webUI: Address;
	noProxy: NoProxy;
	// GET/PUT /system-proxy.
	systemProxy: SystemProxy;
	ipLocation: IPLocation;
	// GET/PUT /default-settings.
	defaultSettings: DefaultSettings;
	udp: UDP;
	dns: DNS;
	fakeIP: FakeIP;
	systemHosts: SystemHosts;
	ip: IP;
	tun: TUN;
	tproxy: TPROXY;
	capture: Capture;
	// The share the config holds, null for rules edited by hand.
	captureAssign: CaptureAssign | null;
	compatibility: CompatibilityOption[];
	defaults: Defaults;
	privileged: PrivilegedStatus;
	raw: RawConfig;
	// GET /rules, which the settings read for the rules that name what they hold.
	rules: Rule[];
	lists: Lists;
	// GET /lists/status.
	listStatus: ListStatus[];
	statusAddress: string;
	statusRunning: boolean;
	// More of GET /status, such as the system and the modes.
	statusExtra: Record<string, unknown>;
	// The language the status tells, which PUT /language changes; undefined as from an older JumpWay.
	language: StatusLanguage | undefined;
	// Whether the status tells JumpWay launches at startup, which PUT /startup changes; undefined
	// as from an older JumpWay.
	startup: StatusStartup | undefined;
	// What GET /raw answers after a PUT; null echoes the written text.
	rawAfterSave: string | null;
	// `${method} ${url}` → 400 text. A "saved, but " text still applies the write first.
	fail: Map<string, string>;
	// `${method} ${url}` that fail at the network level.
	down: Set<string>;
	// `${method} ${url}` whose write is applied but whose answer never arrives.
	lost: Set<string>;
	// `${method} ${url}` whose next answer waits for the promise; its body is fixed when the request arrives.
	delay: Map<string, Promise<void>>;
	// A PUT that changes the web UI address closes the old listener: status stops answering.
	stopOnMove: boolean;
	// The new web UI listener fails to bind: like the tray, the status then names the configured
	// address (port 0 included) with running false, and the PUT reports "saved, but".
	bindFails: boolean;
}

// The page under test and the backend state respond() reads and writes. An entry is a plain
// property here until a test file binds it, through a getter and a setter, to a `let` of its own
// (see useSettingsHarness), so its tests can read and assign it as a bare variable.
export const settings = {} as SettingsState;

let app: ReturnType<typeof mount> | null = null;

const json = (body: unknown) =>
	new Response(JSON.stringify(body), {
		status: 200,
		headers: { 'Content-Type': 'application/json' }
	});
const text = (status: number, body: string) => new Response(body, { status });

export function respond(method: string, url: string, body: unknown): Response {
	const entry = `${method} ${url}`;
	const injected = settings.fail.get(entry);
	if (injected !== undefined && !injected.startsWith(SAVED_PREFIX)) return text(400, injected);
	const answer = () => {
		if (settings.lost.has(entry)) throw new TypeError('Failed to fetch');
		return injected === undefined ? json(null) : text(400, injected);
	};
	switch (url) {
		case '/apis/configs/status':
			return json({
				...statusFixture,
				address: settings.statusAddress,
				running: settings.statusRunning,
				language: settings.language,
				startup: settings.startup,
				...settings.statusExtra
			});
		case '/apis/configs/language': {
			if (injected !== undefined) return text(400, injected);
			const setting = (body as { language: string }).language;
			if (settings.language)
				settings.language = {
					...settings.language,
					setting: setting || undefined,
					current: setting || settings.language.system
				};
			return json(null);
		}
		case '/apis/configs/startup':
			if (injected !== undefined) return text(400, injected);
			if (settings.startup)
				settings.startup = {
					...settings.startup,
					enabled: (body as { enabled: boolean }).enabled
				};
			return json(null);
		case '/apis/stats':
			return json(snapshotFixture);
		case '/apis/stats/summary':
			return json(summaryOf(snapshotFixture));
		case '/apis/configs/rules':
			return json(settings.rules);
		case '/apis/configs/web-ui': {
			if (method === 'GET') return json(settings.webUI);
			const webUI = (settings.webUI = body as Address);
			if (settings.bindFails) {
				settings.statusAddress = (webUI.host || '127.0.0.1') + ':' + webUI.port;
				settings.statusRunning = false;
				return text(
					400,
					SAVED_PREFIX +
						'web_ui: listen tcp ' +
						settings.statusAddress +
						': bind: address already in use'
				);
			}
			settings.statusAddress = webUI.port
				? (webUI.host || '127.0.0.1') + ':' + webUI.port
				: '127.0.0.1:43210';
			if (settings.stopOnMove) settings.down.add('GET /apis/configs/status');
			return answer();
		}
		case '/apis/configs/no-proxy':
			if (method === 'GET') return json(settings.noProxy);
			settings.noProxy = body as NoProxy;
			return answer();
		case '/apis/configs/system-proxy/copy-commands':
			return json(copyCommandsFixture(body as Parameters<typeof copyCommandsFixture>[0]));
		case '/apis/configs/system-proxy':
			if (method === 'GET') return json(settings.systemProxy);
			settings.systemProxy = body as SystemProxy;
			return answer();
		case '/apis/configs/udp':
			if (method === 'GET') return json(settings.udp);
			settings.udp = body as UDP;
			return answer();
		case '/apis/configs/fake-ip':
			if (method === 'GET') return json(settings.fakeIP);
			settings.fakeIP = body as FakeIP;
			return answer();
		case '/apis/configs/system-hosts':
			return json(settings.systemHosts);
		case '/apis/configs/dns': {
			if (method === 'GET') return json(settings.dns);
			// The renames are for the rules, which the server changes along; the DNS keeps none.
			const { renamed: _, ...dns } = body as DNSChange;
			settings.dns = dns;
			return answer();
		}
		case '/apis/configs/ip':
			if (method === 'GET') return json(settings.ip);
			settings.ip = body as IP;
			return answer();
		case '/apis/configs/tun':
			if (method === 'GET') return json(settings.tun);
			settings.tun = body as TUN;
			return answer();
		case '/apis/configs/defaults':
			return json(settings.defaults);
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
		case '/apis/configs/capture/share':
			if (method === 'GET') return json(shareFixture(settings.captureAssign));
			settings.captureAssign = body as CaptureAssign;
			return answer();
		case '/apis/configs/capture/share/preview':
			return json(shareFixture(body as CaptureAssign));
		case '/apis/configs/capture':
			if (method === 'GET') return json(settings.capture);
			settings.capture = body as Capture;
			return answer();
		case '/apis/configs/tproxy':
			if (method === 'GET') return json(settings.tproxy);
			settings.tproxy = body as TPROXY;
			return answer();
		case '/apis/configs/compatibility':
			if (method === 'GET') return json(settings.compatibility);
			if (injected === undefined || injected.startsWith(SAVED_PREFIX)) {
				const switches = body as Record<string, boolean>;
				settings.compatibility = settings.compatibility.map((option) =>
					option.name in switches ? { ...option, enabled: switches[option.name] } : option
				);
			}
			return answer();
		case '/apis/configs/ip-location':
			if (method === 'GET') return json(settings.ipLocation);
			settings.ipLocation = body as IPLocation;
			return answer();
		case '/apis/configs/default-settings':
			if (method === 'GET') return json(settings.defaultSettings);
			settings.defaultSettings = body as DefaultSettings;
			return answer();
		case '/apis/geo/sources':
			return json(geoSourcesFixture);
		case '/apis/privileged': {
			if (method === 'GET') return json(settings.privileged);
			const keep = (body as { keep: boolean }).keep;
			settings.privileged = { ...settings.privileged, keep };
			if (injected !== undefined) return text(400, injected);
			settings.privileged = { ...settings.privileged, installed: keep, listening: keep };
			return json(settings.privileged);
		}
		case '/apis/configs/raw':
			if (method === 'GET') return json(settings.raw);
			settings.raw = { yaml: settings.rawAfterSave ?? (body as RawConfig).yaml };
			return answer();
		case '/apis/configs/lists':
			if (method === 'GET') return json(settings.lists);
			settings.lists = body as Lists;
			return answer();
		case '/apis/configs/lists/status':
			return json(settings.listStatus);
		case '/apis/configs/routing':
			return json(routingFixture);
	}
	if (method === 'POST' && /^\/apis\/configs\/lists\/[^/]+\/refresh$/.test(url)) return answer();
	return text(404, 'not found');
}

export function stubApi() {
	settings.calls = [];
	settings.webUI = structuredClone(webUIFixture);
	settings.noProxy = structuredClone(noProxyFixture);
	settings.systemProxy = {};
	settings.ipLocation = structuredClone(ipLocationFixture);
	settings.defaultSettings = structuredClone(defaultSettingsFixture);
	settings.udp = structuredClone(udpFixture);
	settings.dns = structuredClone(dnsFixture);
	settings.fakeIP = structuredClone(fakeIPFixture);
	settings.systemHosts = structuredClone(systemHostsFixture);
	settings.ip = structuredClone(ipFixture);
	settings.tun = structuredClone(tunFixture);
	settings.tproxy = structuredClone(tproxyFixture);
	settings.capture = structuredClone(captureFixture);
	settings.captureAssign = structuredClone(captureAssignFixture);
	settings.compatibility = structuredClone(compatibilityFixture);
	settings.defaults = structuredClone(defaultsFixture);
	settings.privileged = structuredClone(privilegedFixture);
	settings.raw = structuredClone(rawFixture);
	settings.rules = [];
	settings.lists = structuredClone(listsFixture);
	settings.listStatus = structuredClone(listStatusFixture);
	settings.statusAddress = location.host;
	settings.statusRunning = true;
	settings.statusExtra = {};
	settings.language = undefined;
	settings.startup = undefined;
	settings.rawAfterSave = null;
	settings.fail = new Map();
	settings.down = new Set();
	settings.lost = new Set();
	settings.delay = new Map();
	settings.stopOnMove = false;
	settings.bindFails = false;
	vi.stubGlobal(
		'fetch',
		vi.fn(async (url: string, init?: RequestInit) => {
			const method = init?.method ?? 'GET';
			const body: unknown = init?.body ? JSON.parse(String(init.body)) : undefined;
			settings.calls.push({ method, url, body });
			if (settings.down.has(`${method} ${url}`)) throw new TypeError('Failed to fetch');
			const held = settings.delay.get(`${method} ${url}`);
			settings.delay.delete(`${method} ${url}`);
			// Fixed now: a slow answer still describes the state at the time of the request.
			const response = respond(method, url, body);
			if (held) await held;
			return response;
		})
	);
}

export const settle = () => vi.advanceTimersByTimeAsync(0);
// POST /apis/geo only reads locations, and the preview of the copy commands changes nothing.
export const writes = () =>
	settings.calls.filter(
		(call) =>
			call.method !== 'GET' &&
			call.url !== '/apis/geo' &&
			call.url !== '/apis/configs/system-proxy/copy-commands'
	);
export const requested = (entry: string) =>
	settings.calls.filter((call) => `${call.method} ${call.url}` === entry).length;

export const click = (element: Element | null | undefined) => {
	if (!element) throw new Error('missing element');
	element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));
	flushSync();
};

export const field = (id: string) => {
	const element = settings.target.querySelector<HTMLInputElement | HTMLTextAreaElement>('#' + id);
	if (!element) throw new Error('missing field ' + id);
	return element;
};

export const type = (id: string, value: string) => {
	const element = field(id);
	element.value = value;
	element.dispatchEvent(new Event('input', { bubbles: true }));
	flushSync();
};

export const button = (name: string, root: ParentNode = settings.target) =>
	Array.from(root.querySelectorAll('button')).find(
		(element) => element.textContent?.trim() === name || element.getAttribute('aria-label') === name
	);

const form = (heading: string) =>
	settings.target.querySelector(`form[aria-labelledby="${heading}-heading"]`)!;
export const addressForm = () => form('web-ui');
export const bypassForm = () => form('no-proxy');
export const systemProxyForm = () => form('system-proxy');
export const ipForm = () => form('ip');
export const udpForm = () => form('udp');
export const fakeIPForm = () => form('fake-ip');
export const dnsForm = () => form('dns');
export const transparentForm = () => form('transparent-proxy');
export const tunForm = () => form('tun');
export const tproxyForm = () => form('tproxy');
export const compatibilityForm = () => form('compatibility');
export const languageForm = () => form('language');
export const startupForm = () => form('startup');
export const resetButtons = (root: ParentNode) =>
	Array.from(root.querySelectorAll('[data-reset]')).map((node) => node.getAttribute('aria-label'));
export const badge = (root: ParentNode) =>
	root.querySelector('[role="status"]')?.textContent?.trim() ?? null;
export const alerts = () =>
	Array.from(settings.target.querySelectorAll('main [role="alert"]')).map((node) =>
		node.textContent!.replace(/\s+/g, ' ').trim()
	);
export const notice = () => settings.target.querySelector('main [role="alert"]');
export const confirmDialog = () =>
	settings.target.querySelector<HTMLDialogElement>('dialog[open][data-confirm]');
export const yamlForm = () => settings.target.querySelector('main form')!;

export const MOVED = 'The web UI has moved to 127.0.0.1:1099';
export const UNKNOWN =
	'Saved. The listen address changed. Open the address shown in the tray status item.';
export const UNCONFIRMED =
	"Saved, but the web UI is not confirmed running. The Web UI may have stopped. Use the tray's Edit Config to check ~/.jumpway/config.yaml, then Reload Config to restart it.";
export const UNCONFIRMED_AT = UNCONFIRMED + ' Not confirmed: 127.0.0.1:1099';

export async function render(hash: string) {
	history.replaceState(null, '', '/' + hash);
	settings.target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target: settings.target });
	flushSync();
	await settle();
}

export function teardown() {
	if (app) unmount(app);
	app = null;
	settings.target?.remove();
}

export async function shortcut() {
	document.dispatchEvent(
		new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true })
	);
	await settle();
}

export const unloadArmed = () => {
	const event = new Event('beforeunload', { cancelable: true });
	window.dispatchEvent(event);
	return event.defaultPrevented;
};

// Binds the entries of `binding` (getters and setters over the calling file's own `let`s) into
// `settings`, then gives every test of that file a fresh stub and a clean page. Bindings left by
// another file that shares this module (when test isolation is off) are dropped first.
export function useSettingsHarness(binding: Partial<SettingsState>) {
	for (const key of Object.keys(settings)) delete settings[key as keyof SettingsState];
	Object.defineProperties(settings, Object.getOwnPropertyDescriptors(binding));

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
}
