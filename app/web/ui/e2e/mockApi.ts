import type { Page } from '@playwright/test';
import type {
	Address,
	Defaults,
	DefaultSettings,
	DNS,
	DNSChange,
	GeoDatabaseStatus,
	GeoLocation,
	IP,
	IPLocation,
	Lists,
	Nodes,
	NodesChange,
	WayNode,
	Match,
	RouteTrace,
	ListStatus,
	ModeName,
	NoProxy,
	SystemProxy,
	ObservedReport,
	CompatibilityOption,
	ProcessReport,
	RawConfig,
	Route,
	Routing,
	Rule,
	RuleStatus,
	Snapshot,
	Stats,
	Status,
	SystemHosts,
	TPROXY,
	Capture,
	CaptureAssign,
	TUN,
	UDP,
	FakeIP
} from '../src/lib/types.ts';
import { copyCommandsFixture } from './fixtures/copyCommands.ts';
import {
	defaultSettingsFixture,
	defaultsFixture,
	dnsFixture,
	geoSourcesFixture,
	privilegedFixture,
	ipFixture,
	ipLocationFixture,
	listsFixture,
	listStatusFixture,
	nodesFixture,
	noProxyFixture,
	compatibilityFixture,
	processesFixture,
	rawFixture,
	routingFixture,
	rulesFixture,
	snapshotFixture,
	statsOf,
	statusFixture,
	summaryOf,
	systemHostsFixture,
	tproxyFixture,
	captureFixture,
	captureAssignFixture,
	shareFixture,
	tproxyExplanationFixture,
	tunExplanationFixture,
	tunFixture,
	udpFixture,
	fakeIPFixture,
	webUIFixture
} from './fixtures/api.ts';

export interface Write {
	method: string;
	path: string;
	body: unknown;
}

export interface MockApi {
	status: Status;
	rules: Rule[];
	snapshot: Snapshot;
	processes: ProcessReport;
	// GET /apis/processes/targets.
	observed: ObservedReport;
	// Answers of POST /apis/geo by IP address; others are "local". Lookups are not recorded as writes.
	geo: Record<string, GeoLocation>;
	// GET /apis/geo/status.
	geoDatabase: GeoDatabaseStatus;
	webUI: Address;
	noProxy: NoProxy;
	// GET/PUT /apis/configs/system-proxy.
	systemProxy: SystemProxy;
	ipLocation: IPLocation;
	// GET/PUT /apis/configs/default-settings: what the items that leave a field empty take for it.
	defaultSettings: DefaultSettings;
	udp: UDP;
	dns: DNS;
	fakeIP: FakeIP;
	// GET /apis/configs/system-hosts.
	systemHosts: SystemHosts;
	ip: IP;
	tun: TUN;
	tproxy: TPROXY;
	capture: Capture;
	captureAssign: CaptureAssign | null;
	compatibility: CompatibilityOption[];
	defaults: Defaults;
	raw: RawConfig;
	// GET /apis/configs/nodes: the nodes the hops can name, and the rules that name each, which the
	// mock tells afresh from the rules.
	nodes: Nodes;
	// The lists of the configuration, in its order, each with its name.
	lists: Lists;
	// GET /apis/configs/lists/status: how the lists run. A saved list that is new starts counting
	// its manual entries, its URLs being downloaded; a refresh ends the downloads. The format a
	// source that names none was read in is saved as its own by then, as the engine saves it.
	listStatus: ListStatus[];
	// GET /apis/configs/dns/hosts-files/status: how the hosts files of each DNS run, kept as the
	// lists' are.
	hostsFileStatus: ListStatus[];
	// GET /apis/configs/routing.
	routing: Routing;
	// A PUT that changes the web UI address closes the listener serving this page: status stops answering.
	stopOnMove: boolean;
	// The new web UI listener fails to bind: like the tray, the status then names the configured
	// address (port 0 included) with running false, and the PUT answers "saved, but".
	bindFails: boolean;
	// Paths that currently fail at the network level (connection refused).
	down: Set<string>;
	// Paths whose write is applied but whose answer is lost on the way back (connection reset).
	lost: Set<string>;
	// `${method} ${path}` whose next answer waits for the promise; its body is fixed when the
	// request arrives, like a server that answered slowly.
	delay: Map<string, Promise<void>>;
	// `${method} ${path}` of every request, in order.
	requests: string[];
	// Every POST/PUT/DELETE with its JSON body, in order.
	writes: Write[];
	// The explain requests, which change nothing and so are no writes.
	explained: Write[];
	// The traces asked for, which change nothing either.
	traced: { routes: Route[]; address: string; network?: string; protocol?: string }[];
	// `${method} ${path}` → 400 text/plain answer. A "saved, but " text still applies the write first.
	fail: Map<string, string>;
}

const SAVED_PREFIX = 'saved, but ';

// The ways of a forward way and of its routes, at any depth.
function waysOf(
	way: WayNode[] | null | undefined,
	routes: Route[] | null | undefined
): (WayNode[] | null | undefined)[] {
	return [way, ...(routes ?? []).flatMap((route) => waysOf(route.way, route.routes))];
}

// The rules whose hops name each node, by node name, as config.NodeUsers tells them.
function nodeUsers(rules: Rule[], nodes: Nodes): Record<string, string[]> {
	const known = new Set([...(nodes.nodes ?? []), ...(nodes.ssh_nodes ?? [])].map((n) => n.name));
	const users: Record<string, string[]> = {};
	for (const rule of rules) {
		for (const way of [rule.listen?.way, ...waysOf(rule.forward?.way, rule.forward?.routes)]) {
			for (const hop of way ?? []) {
				if (typeof hop !== 'object' || Array.isArray(hop) || !hop) continue;
				for (const entry of hop.lb ?? []) {
					if (known.has(entry) && !(users[entry] ??= []).includes(rule.name))
						users[entry].push(rule.name);
				}
			}
		}
	}
	return users;
}
const RULE_PATH = /^\/apis\/configs\/rules\/([^/]+)$/;
const CONNECTION_PATH = /^\/apis\/stats\/connections\/(\d+)$/;
const MODE_PATH = /^\/apis\/configs\/modes\/([^/]+)$/;
const LIST_REFRESH_PATH = /^\/apis\/configs\/lists\/([^/]+)\/refresh$/;
const HOSTS_REFRESH_PATH = /^\/apis\/configs\/dns\/([^/]+)\/hosts-files\/refresh$/;

type MockSource = { url?: string; file?: string; format?: string };

// The state of saved sources, by name, as lists.Manager keeps it: a source still read from where
// it was keeps its state, a file added is read at once and a URL added is being downloaded.
function sourcesStatus(
	before: ListStatus[],
	sources: Record<string, { entries: number; sources: MockSource[] }>,
	previous: Record<string, MockSource[]>
): ListStatus[] {
	const where = (source: MockSource) => `${source.url ?? ''}\n${source.file ?? ''}`;
	return Object.keys(sources)
		.sort()
		.map((name) => {
			const old = before.find((status) => status.name === name)?.sources ?? [];
			const was = (previous[name] ?? []).map(where);
			const states = sources[name].sources.map(
				(source) =>
					old[was.indexOf(where(source))] ??
					(source.url
						? { entries: 0, loading: true }
						: { entries: 0, format: 'text', updated: new Date().toISOString() })
			);
			const entries = states.reduce((sum, state) => sum + state.entries, sources[name].entries);
			return states.length ? { name, entries, sources: states } : { name, entries };
		});
}

// Like the engine, the format a source that names none was read in saved as its own.
function saveDetected(lists: Lists, statuses: ListStatus[]) {
	for (const status of statuses) {
		(status.sources ?? []).forEach((state, index) => {
			const source = lists.find((list) => list.name === status.name)?.sources?.[index];
			if (!source || (source.format && source.format !== 'auto')) return;
			if (state.format && state.format !== 'auto' && state.updated && !state.error)
				source.format = state.format;
		});
	}
}

// Like lists.Manager.Refresh, the downloads over at once.
function refreshSources(statuses: ListStatus[], name: string, missing: string): string | null {
	const status = statuses.find((entry) => entry.name === name);
	if (!status) return missing;
	for (const source of status.sources ?? []) {
		source.loading = undefined;
		source.error = undefined;
		source.updated = new Date().toISOString();
	}
	return null;
}

// As the server traces a connection along routes, by what a mock can tell: domains, ports,
// networks and protocols, and what puts conditions together. The other kinds match nothing.
function traceRoute(
	routes: Route[],
	address: string,
	network: string,
	protocol: string
): RouteTrace {
	const at = /^(.*):(\d+)$/.exec(address);
	const host = (at ? at[1] : address).toLowerCase();
	const ports: Record<string, number> = { http: 80, ssh: 22, socks4: 1080, socks5: 1080 };
	const port = at ? Number(at[2]) : (ports[protocol] ?? 443);
	const isAddress = /^[\d.]+$/.test(host);
	const listOf = (value: unknown): Match[] =>
		Array.isArray(value) ? (value as Match[]) : value ? [value as Match] : [];
	const valuesOf = (value: unknown): string[] =>
		(Array.isArray(value) ? value : [value]).map(String);
	const kind = (name: string, values: string[]): boolean => {
		if (name === 'domain')
			return values.some((value) =>
				value.startsWith('*.') ? host.endsWith(value.slice(1)) : host === value
			);
		if (name === 'ip') return values.includes(host);
		if (name === 'port') return values.includes(String(port));
		if (name === 'network') return values.includes(network);
		if (name === 'protocol') return values.includes(protocol);
		return false;
	};
	const matches = (match: Match | null | undefined): boolean => {
		if (!match) return true;
		const either = listOf(match.or);
		return (
			Object.entries(match).every(
				([name, values]) => ['not', 'and', 'or'].includes(name) || kind(name, valuesOf(values))
			) &&
			!listOf(match.not).some(matches) &&
			listOf(match.and).every(matches) &&
			(!either.length || either.some(matches))
		);
	};
	const path: number[] = [];
	for (let level = routes; level.length;) {
		const index = level.findIndex((route) => matches(route.match));
		if (index < 0) break;
		path.push(index);
		if (level[index].rule) {
			// As the rule handed the connection does not show here: by none of its routes.
			return {
				path,
				network,
				...(protocol ? { protocol } : {}),
				port,
				...(isAddress ? { address: host } : { domain: host }),
				rules: [{ rule: level[index].rule!, path: [] }]
			};
		}
		level = level[index].routes ?? [];
	}
	return {
		path,
		network,
		...(protocol ? { protocol } : {}),
		port,
		...(isAddress ? { address: host } : { domain: host })
	};
}

const text = (status: number, body: string) => ({ status, contentType: 'text/plain', body });

// Like metrics.Registry.Reset: every counter (live connections included) restarts from zero,
// only targets with a live connection survive, and `since` moves to now.
function resetSnapshot(snapshot: Snapshot, now: string): void {
	const zero = (): Stats => statsOf({});
	snapshot.since = now;
	for (const rule of snapshot.rules ?? []) {
		rule.stats = zero();
		for (const way of [rule.listen, rule.forward]) {
			for (const hop of way ?? []) {
				hop.stats = zero();
				for (const url of hop.urls ?? []) url.stats = zero();
			}
		}
		const live = new Set((rule.connections ?? []).map((connection) => connection.target));
		rule.targets = (rule.targets ?? []).filter((target) => live.has(target.address));
		for (const target of rule.targets) target.stats = zero();
		for (const connection of rule.connections ?? []) {
			connection.stats = zero();
			connection.started = now;
		}
		rule.targets_evicted = 0;
	}
}

// Like the status API: virtual endpoints report virtual://channel and never count as remote.
const runtimeOf = (rule: Rule): RuleStatus => ({
	name: rule.name,
	address: rule.listen.virtual
		? 'virtual://' + rule.listen.virtual
		: (rule.listen.host || '127.0.0.1') + ':' + rule.listen.port,
	target: rule.forward.virtual
		? 'virtual://' + rule.forward.virtual
		: rule.forward.port
			? (rule.forward.host || '127.0.0.1') + ':' + rule.forward.port
			: undefined,
	remote: !rule.listen.virtual && Array.isArray(rule.listen.way) && rule.listen.way.length > 0,
	running: !rule.disabled
});

// Serves /apis from in-memory fixtures; mutations mirror the backend's validation messages.
export async function installMockApi(
	page: Page,
	overrides: Partial<MockApi> = {}
): Promise<MockApi> {
	const api: MockApi = {
		status: structuredClone(statusFixture),
		rules: structuredClone(rulesFixture),
		snapshot: structuredClone(snapshotFixture),
		processes: structuredClone(processesFixture),
		observed: { targets: [], evicted: 0 },
		geo: {},
		geoDatabase: { state: 'ready' },
		webUI: structuredClone(webUIFixture),
		noProxy: structuredClone(noProxyFixture),
		systemProxy: {},
		ipLocation: structuredClone(ipLocationFixture),
		defaultSettings: structuredClone(defaultSettingsFixture),
		udp: structuredClone(udpFixture),
		dns: structuredClone(dnsFixture),
		fakeIP: structuredClone(fakeIPFixture),
		systemHosts: structuredClone(systemHostsFixture),
		ip: structuredClone(ipFixture),
		tun: structuredClone(tunFixture),
		tproxy: structuredClone(tproxyFixture),
		capture: structuredClone(captureFixture),
		captureAssign: structuredClone(captureAssignFixture),
		compatibility: structuredClone(compatibilityFixture),
		defaults: structuredClone(defaultsFixture),
		raw: structuredClone(rawFixture),
		nodes: structuredClone(nodesFixture),
		lists: structuredClone(listsFixture),
		listStatus: structuredClone(listStatusFixture),
		hostsFileStatus: [],
		routing: structuredClone(routingFixture),
		stopOnMove: false,
		bindFails: false,
		down: new Set(),
		lost: new Set(),
		delay: new Map(),
		requests: [],
		writes: [],
		explained: [],
		traced: [],
		fail: new Map(),
		...overrides
	};
	const statusRules = () => (api.status.rules ??= []);

	function create(rule: Rule): string | null {
		if (!rule.name) return 'rule name is empty';
		if (api.rules.some((entry) => entry.name === rule.name))
			return `rule ${JSON.stringify(rule.name)} already exists`;
		api.rules.push(rule);
		statusRules().push(runtimeOf(rule));
		return null;
	}

	function update(name: string, rule: Rule): string | null {
		const index = api.rules.findIndex((entry) => entry.name === name);
		if (index < 0) return `rule ${JSON.stringify(name)} not found`;
		if (rule.name !== name && api.rules.some((entry) => entry.name === rule.name))
			return `rule ${JSON.stringify(rule.name)} already exists`;
		api.rules[index] = rule;
		const runtime = statusRules().findIndex((entry) => entry.name === name);
		if (runtime >= 0) statusRules()[runtime] = { ...statusRules()[runtime], ...runtimeOf(rule) };
		return null;
	}

	function remove(name: string): string | null {
		const index = api.rules.findIndex((entry) => entry.name === name);
		if (index < 0) return `rule ${JSON.stringify(name)} not found`;
		api.rules.splice(index, 1);
		api.status.rules = statusRules().filter((entry) => entry.name !== name);
		return null;
	}

	// Like config.Validate: the download rule is empty or a proxy rule, and the update interval empty or a duration of
	// an hour at least, written here in hours, minutes and seconds.
	function updateDefaultSettings(defaults: DefaultSettings): string | null {
		const { download_rule: rule, update_interval: interval } = defaults;
		const named = api.rules.find((entry) => entry.name === rule);
		if (rule && !named) return `defaults.download_rule ${JSON.stringify(rule)} is not a rule`;
		if (named && ((named.forward.port ?? 0) > 0 || named.forward.virtual))
			return `defaults.download_rule ${JSON.stringify(rule)} forwards to a fixed target, not a proxy rule`;
		if (interval) {
			const [, hours, minutes, seconds] =
				/^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s)?$/.exec(interval) ?? [];
			if (!hours && !minutes && !seconds)
				return `defaults.update_interval ${JSON.stringify(interval)} is not a duration such as "24h"`;
			if (Number(hours ?? 0) * 3600 + Number(minutes ?? 0) * 60 + Number(seconds ?? 0) < 3600)
				return `defaults.update_interval ${interval} is shorter than 1h0m0s`;
		}
		api.defaultSettings = structuredClone(defaults);
		return null;
	}

	// Port 0 lets the server pick one; the mock's pick is fixed so tests can assert the link.
	function updateWebUI(address: Address): string | null {
		if (!Number.isInteger(address.port) || address.port < 0 || address.port > 65535)
			return `web_ui.port ${address.port} is out of range (0-65535)`;
		const changed = address.host !== api.webUI.host || address.port !== api.webUI.port;
		api.webUI = address;
		if (api.bindFails) {
			api.status.address = (address.host || '127.0.0.1') + ':' + address.port;
			api.status.running = false;
			return `${SAVED_PREFIX}web_ui: listen tcp ${api.status.address}: bind: address already in use`;
		}
		api.status.address = address.port
			? (address.host || '127.0.0.1') + ':' + address.port
			: '127.0.0.1:43210';
		if (api.stopOnMove && changed) api.down.add('/apis/configs/status');
		return null;
	}

	function updateRaw(raw: RawConfig): string | null {
		if (!raw.yaml.trim()) return 'config is empty';
		api.raw = { yaml: raw.yaml };
		return null;
	}

	// Runs a mode from a rule as JumpWay does: one it cannot run from is refused.
	function selectMode(mode: ModeName, rule: string): string | null {
		const modes = api.status.modes;
		const key = mode === 'system-proxy' ? 'system_proxy' : 'transparent_proxy';
		if (!modes?.[key]?.supported) return `mode ${JSON.stringify(mode)} is not offered here`;
		if (rule && !(modes[key].rules ?? []).includes(rule))
			return `mode ${JSON.stringify(mode)} cannot run from rule ${JSON.stringify(rule)}`;
		modes[key] = { ...modes[key], rule: rule || undefined };
		if (mode === 'transparent-proxy') api.capture = { ...api.capture, rule: rule || undefined };
		return null;
	}

	function selectLanguage(language: string): string | null {
		const shared = api.status.language;
		if (!shared) return 'mock API: no language';
		if (language && language !== 'en' && language !== 'zh')
			return `language ${JSON.stringify(language)} is unknown`;
		api.status.language = {
			...shared,
			setting: language || undefined,
			current: language || shared.system
		};
		return null;
	}

	// Like NodesChange.Apply, then config.Validate: the hops follow the nodes renamed, and a node a
	// hop still names cannot be left out.
	function updateNodes(change: NodesChange): string | null {
		const follow = (way: WayNode[] | null | undefined) => {
			for (const hop of way ?? []) {
				if (typeof hop !== 'object' || Array.isArray(hop) || !hop) continue;
				hop.lb = (hop.lb ?? []).map((entry) => change.renamed?.[entry] ?? entry);
			}
		};
		const rules = structuredClone(api.rules);
		for (const rule of rules) {
			follow(rule.listen?.way);
			for (const way of waysOf(rule.forward?.way, rule.forward?.routes)) follow(way);
		}
		const names = new Set([
			...change.nodes.map((node) => node.name),
			...(change.ssh_config.enabled ? (api.nodes.ssh_nodes ?? []).map((node) => node.name) : [])
		]);
		for (const [index, rule] of rules.entries()) {
			for (const way of [rule.listen?.way, ...waysOf(rule.forward?.way, rule.forward?.routes)]) {
				for (const hop of way ?? []) {
					if (typeof hop !== 'object' || Array.isArray(hop) || !hop) continue;
					const missing = (hop.lb ?? []).find((entry) => !entry.includes(':') && !names.has(entry));
					if (missing)
						return `rules[${index}]: proxy URL ${JSON.stringify(missing)} has no scheme (e.g. socks5://host:1080) and names no node of nodes`;
				}
			}
		}
		api.rules = rules;
		api.nodes = {
			...api.nodes,
			nodes: structuredClone(change.nodes),
			ssh_config: change.ssh_config
		};
		return null;
	}

	// Like config.Validate: a list a route still matches by cannot be left out. The lists that stay
	// keep how they run, and a new one starts from its manual entries.
	function updateLists(lists: Lists): string | null {
		// The routes of a way, then those after the way of each: the first list that is gone.
		const missing = (routes: Route[] | null | undefined, field: string): string | null => {
			for (const [position, route] of (routes ?? []).entries()) {
				const named = route.match?.list;
				for (const name of Array.isArray(named) ? named : named ? [named] : []) {
					if (typeof name === 'string' && !lists.some((list) => list.name === name))
						return `${field}[${position}].match.list ${JSON.stringify(name)} is not a list of lists`;
				}
				const after = missing(route.routes, `${field}[${position}].routes`);
				if (after) return after;
			}
			return null;
		};
		for (const [index, rule] of api.rules.entries()) {
			const error = missing(rule.forward.routes, `rules[${index}].forward.routes`);
			if (error) return error;
		}
		const previous = Object.fromEntries(api.lists.map((list) => [list.name, list.sources ?? []]));
		// A copy: what the server saves later is not what was sent.
		api.lists = structuredClone(lists);
		api.listStatus = sourcesStatus(
			api.listStatus,
			Object.fromEntries(
				lists.map((list) => [
					list.name,
					{ entries: (list.entries ?? []).length, sources: list.sources ?? [] }
				])
			),
			previous
		);
		return null;
	}

	// Installs or removes the service that launches JumpWay at startup, where there is one.
	function setStartup(enabled: boolean): string | null {
		const shared = api.status.startup;
		if (!shared?.supported) return 'launching at startup is not offered here';
		api.status.startup = { ...shared, enabled };
		return null;
	}

	function disconnect(id: number): string | null {
		for (const rule of api.snapshot.rules ?? []) {
			const index = (rule.connections ?? []).findIndex((connection) => connection.id === id);
			if (index >= 0) {
				rule.connections!.splice(index, 1);
				return null;
			}
		}
		return `connection ${id} not found`;
	}

	await page.route('**/apis/**', async (route) => {
		const request = route.request();
		const path = new URL(request.url()).pathname;
		const method = request.method();
		api.requests.push(`${method} ${path}`);
		if (api.down.has(path)) return route.abort('connectionrefused');
		const held = api.delay.get(`${method} ${path}`);
		api.delay.delete(`${method} ${path}`);
		const json = async (body: unknown) => {
			const payload = JSON.stringify(body);
			if (held) await held;
			return route.fulfill({ status: 200, contentType: 'application/json', body: payload });
		};
		if (method === 'POST' && path === '/apis/geo') {
			const { addresses } = request.postDataJSON() as { addresses: string[] };
			const locations = Object.fromEntries(
				addresses.map((address) => [address, api.geo[address] ?? { status: 'local' }])
			);
			return json({ locations });
		}
		const injected = api.fail.get(`${method} ${path}`);
		if (method === 'POST' && path === '/apis/configs/routes/trace') {
			const asked = request.postDataJSON() as {
				routes: Route[];
				address: string;
				network?: string;
				protocol?: string;
			};
			api.traced.push(asked);
			if (!asked.address.trim()) return text(400, 'address is empty');
			return json(
				traceRoute(asked.routes, asked.address.trim(), asked.network || 'tcp', asked.protocol ?? '')
			);
		}
		if (method === 'POST' && path === '/apis/configs/system-proxy/copy-commands')
			return json(copyCommandsFixture(request.postDataJSON()));
		if (method === 'POST' && path === '/apis/configs/capture/share/preview') {
			return json(shareFixture(request.postDataJSON() as CaptureAssign));
		}
		if (method === 'POST' && path.endsWith('/explain')) {
			api.explained.push({ method, path, body: request.postDataJSON() });
			if (injected !== undefined) return route.fulfill(text(400, injected));
			if (path === '/apis/configs/tun/explain') return json(tunExplanationFixture);
			if (path === '/apis/configs/tproxy/explain') {
				const { backend } = request.postDataJSON() as TPROXY;
				return json({ ...tproxyExplanationFixture, backend: backend ?? 'iptables' });
			}
		}
		if (method !== 'GET') {
			api.writes.push({
				method,
				path,
				body: method === 'DELETE' ? undefined : request.postDataJSON()
			});
		}
		if (injected !== undefined && !injected.startsWith(SAVED_PREFIX))
			return route.fulfill(text(400, injected));
		const match = RULE_PATH.exec(path);
		const name = match ? decodeURIComponent(match[1]) : null;
		const connection = CONNECTION_PATH.exec(path);
		if (method === 'GET') {
			switch (path) {
				case '/apis/configs/status':
					return json(api.status);
				case '/apis/configs/rules':
					return json(api.rules);
				case '/apis/configs/web-ui':
					return json(api.webUI);
				case '/apis/configs/no-proxy':
					return json(api.noProxy);
				case '/apis/configs/system-proxy':
					return json(api.systemProxy);
				case '/apis/configs/udp':
					return json(api.udp);
				case '/apis/configs/dns':
					return json(api.dns);
				case '/apis/configs/fake-ip':
					return json(api.fakeIP);
				case '/apis/configs/system-hosts':
					return json(api.systemHosts);
				case '/apis/configs/ip':
					return json(api.ip);
				case '/apis/configs/tun':
					return json(api.tun);
				case '/apis/configs/tproxy':
					return json(api.tproxy);
				case '/apis/configs/capture':
					return json(api.capture);
				case '/apis/configs/capture/share':
					return json(shareFixture(api.captureAssign));
				case '/apis/configs/defaults':
					return json(api.defaults);
				case '/apis/configs/raw':
					return json(api.raw);
				case '/apis/configs/ip-location':
					return json(api.ipLocation);
				case '/apis/configs/default-settings':
					return json(api.defaultSettings);
				case '/apis/configs/compatibility':
					return json(api.compatibility);
				case '/apis/configs/nodes':
					return json({ ...api.nodes, users: nodeUsers(api.rules, api.nodes) });
				case '/apis/configs/lists':
					return json(api.lists);
				case '/apis/configs/lists/status':
					saveDetected(api.lists, api.listStatus);
					return json(api.listStatus);
				case '/apis/configs/dns/hosts-files/status':
					return json(api.hostsFileStatus);
				case '/apis/configs/routing':
					return json(api.routing);
				case '/apis/geo/sources':
					return json(geoSourcesFixture);
				case '/apis/privileged':
					return json(privilegedFixture);
				case '/apis/geo/status':
					return json(api.geoDatabase);
				case '/apis/stats':
					return json(api.snapshot);
				case '/apis/stats/summary':
					return json(summaryOf(api.snapshot));
				case '/apis/processes':
					return json(api.processes);
				case '/apis/processes/targets':
					return json(api.observed);
			}
			if (name !== null) {
				const rule = api.rules.find((entry) => entry.name === name);
				return rule
					? json(rule)
					: route.fulfill(text(400, `rule ${JSON.stringify(name)} not found`));
			}
			return route.fulfill(text(400, `mock API: unsupported ${method} ${path}`));
		}
		const body = api.writes.at(-1)!.body;
		let error: string | null;
		if (method === 'POST' && path === '/apis/configs/rules') error = create(body as Rule);
		else if (method === 'PUT' && name !== null) error = update(name, body as Rule);
		else if (method === 'DELETE' && name !== null) error = remove(name);
		else if (method === 'PUT' && path === '/apis/configs/web-ui')
			error = updateWebUI(body as Address);
		else if (method === 'PUT' && path === '/apis/configs/no-proxy') {
			api.noProxy = body as NoProxy;
			error = null;
		} else if (method === 'PUT' && path === '/apis/configs/system-proxy') {
			api.systemProxy = body as SystemProxy;
			error = null;
		} else if (method === 'PUT' && path === '/apis/configs/udp') {
			api.udp = body as UDP;
			error = null;
		} else if (method === 'PUT' && path === '/apis/configs/dns') {
			// The renames are for the rules, which a real server changes along; the DNS keeps none.
			const { renamed: _, ...dns } = body as DNSChange;
			const previous = Object.fromEntries(
				(api.dns.groups ?? []).map((group) => [group.name, group.hosts_files ?? []])
			);
			api.dns = dns;
			api.hostsFileStatus = sourcesStatus(
				api.hostsFileStatus,
				Object.fromEntries(
					(dns.groups ?? [])
						.filter((group) => group.hosts_files?.length)
						.map((group) => [group.name, { entries: 0, sources: group.hosts_files ?? [] }])
				),
				previous
			);
			error = null;
		} else if (method === 'PUT' && path === '/apis/configs/fake-ip') {
			api.fakeIP = body as FakeIP;
			error = null;
		} else if (method === 'PUT' && path === '/apis/configs/ip') {
			const ip = body as IP;
			error =
				ip.disable_ipv4 && ip.disable_ipv6
					? 'ip.disable_ipv4 and ip.disable_ipv6 cannot both be set: no address would be left'
					: null;
			if (!error) api.ip = ip;
		} else if (method === 'PUT' && path === '/apis/configs/tun') {
			api.tun = body as TUN;
			error = null;
		} else if (method === 'PUT' && path === '/apis/configs/tproxy') {
			api.tproxy = body as TPROXY;
			error = null;
		} else if (method === 'PUT' && path === '/apis/configs/capture/share') {
			api.captureAssign = body as CaptureAssign;
			error = null;
		} else if (method === 'PUT' && path === '/apis/configs/capture') {
			api.capture = body as Capture;
			error = null;
		} else if (method === 'PUT' && path === '/apis/configs/compatibility') {
			const switches = body as Record<string, boolean>;
			api.compatibility = api.compatibility.map((option) =>
				option.name in switches ? { ...option, enabled: switches[option.name] } : option
			);
			error = null;
		} else if (method === 'PUT' && path === '/apis/configs/ip-location') {
			api.ipLocation = body as IPLocation;
			error = null;
		} else if (method === 'PUT' && path === '/apis/configs/default-settings')
			error = updateDefaultSettings(body as DefaultSettings);
		else if (method === 'PUT' && path === '/apis/configs/lists') error = updateLists(body as Lists);
		else if (method === 'PUT' && path === '/apis/configs/nodes')
			error = updateNodes(body as NodesChange);
		else if (method === 'POST' && LIST_REFRESH_PATH.test(path)) {
			const name = decodeURIComponent(LIST_REFRESH_PATH.exec(path)![1]);
			error = refreshSources(api.listStatus, name, `list ${JSON.stringify(name)} not found`);
		} else if (method === 'POST' && HOSTS_REFRESH_PATH.test(path)) {
			const name = decodeURIComponent(HOSTS_REFRESH_PATH.exec(path)![1]);
			error = refreshSources(
				api.hostsFileStatus,
				name,
				`DNS ${JSON.stringify(name)} has no hosts files`
			);
		} else if (method === 'PUT' && path === '/apis/configs/raw')
			error = updateRaw(body as RawConfig);
		else if (method === 'PUT' && MODE_PATH.test(path))
			error = selectMode(MODE_PATH.exec(path)![1] as ModeName, (body as { rule: string }).rule);
		else if (method === 'PUT' && path === '/apis/configs/language')
			error = selectLanguage((body as { language: string }).language);
		else if (method === 'PUT' && path === '/apis/configs/startup')
			error = setStartup((body as { enabled: boolean }).enabled);
		else if (method === 'DELETE' && path === '/apis/stats') {
			resetSnapshot(api.snapshot, new Date().toISOString());
			error = null;
		} else if (method === 'DELETE' && connection) error = disconnect(Number(connection[1]));
		else return route.fulfill(text(400, `mock API: unsupported ${method} ${path}`));
		if (error !== null) return route.fulfill(text(400, error));
		if (api.lost.has(path)) return route.abort('connectionreset');
		return injected === undefined ? json(null) : route.fulfill(text(400, injected));
	});
	return api;
}

export const count = (api: MockApi, entry: string): number =>
	api.requests.filter((request) => request === entry).length;
