import { redactCredentials } from './format';
import { t } from './i18n.svelte';
import type {
	Capture,
	CaptureAssign,
	CaptureShare,
	Address,
	Bandwidth,
	Route,
	RouteTrace,
	CompatibilityOption,
	Defaults,
	DefaultSettings,
	DNS,
	DNSChange,
	DNSLeak,
	ExitIP,
	Exits,
	FakeIP,
	GeoDatabaseStatus,
	GeoResult,
	GeoSources,
	IP,
	IPLocation,
	IPv6Exit,
	Latency,
	Lists,
	Nodes,
	NodesChange,
	ListStatus,
	ModeName,
	NoProxy,
	SystemProxy,
	CopyCommands,
	ObservedReport,
	PrivilegedStatus,
	ProbeVia,
	ProbeVias,
	ProcessReport,
	RawConfig,
	Routing,
	Rule,
	Snapshot,
	Status,
	Summary,
	SystemHosts,
	TPROXY,
	TPROXYExplanation,
	TUN,
	TUNExplanation,
	UDP,
	UDPTest
} from './types';

// Mirrors configs.SavedPrefix: the config was written, only the reload failed.
export const SAVED_PREFIX = 'saved, but ';
export const REQUEST_TIMEOUT_MS = 15_000;

const CONFIGS = '/apis/configs';
const STATS = '/apis/stats';
const PROCESSES = '/apis/processes';
const GEO = '/apis/geo';
const PRIVILEGED = '/apis/privileged';
const DIAGNOSTICS = '/apis/diagnostics';

// A probe gives up after 10 seconds on the server (diagnostics.probeTimeout), its dial included: this waits longer.
const PROBE_TIMEOUT_MS = 10_000 + REQUEST_TIMEOUT_MS;
// A bandwidth test gives up after 25 seconds on the server (diagnostics.bandwidthTimeout).
const BANDWIDTH_TIMEOUT_MS = 25_000 + REQUEST_TIMEOUT_MS;

// Installing or removing the privileged service may wait for the administrator prompt, which the server gives up on
// after 5 minutes (authorization.changeTimeout): this waits longer, for the server's answer.
const PRIVILEGED_TIMEOUT_MS = 5 * 60_000 + REQUEST_TIMEOUT_MS;

type ApiErrorKind = 'http' | 'invalid' | 'network' | 'timeout' | 'aborted';

export class ApiError extends Error {
	constructor(
		readonly kind: ApiErrorKind,
		message: string,
		readonly status: number | null
	) {
		super(message);
		this.name = 'ApiError';
	}

	get saved(): boolean {
		return this.kind === 'http' && this.message.startsWith(SAVED_PREFIX);
	}

	get unreachable(): boolean {
		return this.kind === 'network' || this.kind === 'timeout';
	}
}

export const isAborted = (error: unknown): boolean =>
	error instanceof ApiError && error.kind === 'aborted';

// Display text for any failure; server messages may echo proxy URLs, so credentials are masked here.
export function errorMessage(error: unknown): string {
	if (error instanceof ApiError) {
		switch (error.kind) {
			case 'aborted':
				return '';
			case 'invalid':
				return t('invalidResponse');
			case 'network':
			case 'timeout':
				return t('unreachable');
		}
	}
	const message = error instanceof Error ? error.message : '';
	return message ? redactCredentials(message) : t('requestFailed');
}

interface RequestOptions {
	method?: 'GET' | 'POST' | 'PUT' | 'DELETE';
	body?: unknown;
	signal?: AbortSignal;
	timeoutMs?: number;
}

export async function request<T>(
	url: string,
	{ method = 'GET', body, signal, timeoutMs = REQUEST_TIMEOUT_MS }: RequestOptions = {}
): Promise<T> {
	const controller = new AbortController();
	let timedOut = false;
	const timer = setTimeout(() => {
		timedOut = true;
		controller.abort();
	}, timeoutMs);
	const forwardAbort = () => controller.abort();
	if (signal?.aborted) forwardAbort();
	else signal?.addEventListener('abort', forwardAbort, { once: true });
	try {
		if (controller.signal.aborted) throw new ApiError('aborted', 'aborted', null);
		const response = await fetch(url, {
			method,
			headers:
				body === undefined
					? { Accept: 'application/json' }
					: { Accept: 'application/json', 'Content-Type': 'application/json' },
			body: body === undefined ? undefined : JSON.stringify(body),
			cache: 'no-store',
			signal: controller.signal
		});
		const text = await response.text();
		if (!response.ok) throw new ApiError('http', text, response.status);
		try {
			return JSON.parse(text) as T;
		} catch {
			throw new ApiError('invalid', 'unreadable response', response.status);
		}
	} catch (error) {
		if (error instanceof ApiError) throw error;
		if (controller.signal.aborted) {
			throw new ApiError(timedOut ? 'timeout' : 'aborted', timedOut ? 'timeout' : 'aborted', null);
		}
		throw new ApiError('network', error instanceof Error ? error.message : String(error), null);
	} finally {
		clearTimeout(timer);
		signal?.removeEventListener('abort', forwardAbort);
	}
}

const rulePath = (name: string) => CONFIGS + '/rules/' + encodeURIComponent(name);

export const privilegedApi = {
	get: (signal?: AbortSignal) => request<PrivilegedStatus>(PRIVILEGED, { signal }),
	update: (installed: boolean, signal?: AbortSignal) =>
		request<PrivilegedStatus>(PRIVILEGED, {
			method: 'PUT',
			body: { installed },
			signal,
			timeoutMs: PRIVILEGED_TIMEOUT_MS
		})
};

// A config section read with GET and replaced with PUT at the same path, with a body of W.
function resource<T, W = T>(path: string) {
	return {
		get: (signal?: AbortSignal) => request<T>(path, { signal }),
		update: (value: W, signal?: AbortSignal) =>
			request<null>(path, { method: 'PUT', body: value, signal })
	};
}

const sections = {
	webUI: resource<Address>(CONFIGS + '/web-ui'),
	noProxy: resource<NoProxy>(CONFIGS + '/no-proxy'),
	systemProxy: resource<SystemProxy>(CONFIGS + '/system-proxy'),
	ipLocation: resource<IPLocation>(CONFIGS + '/ip-location'),
	defaultSettings: resource<DefaultSettings>(CONFIGS + '/default-settings'),
	udp: resource<UDP>(CONFIGS + '/udp'),
	// The DNS is read as it is, and written with the groups it renames, see DNSChange.
	dns: resource<DNS, DNSChange>(CONFIGS + '/dns'),
	fakeIP: resource<FakeIP>(CONFIGS + '/fake-ip'),
	ip: resource<IP>(CONFIGS + '/ip'),
	tun: resource<TUN>(CONFIGS + '/tun'),
	tproxy: resource<TPROXY>(CONFIGS + '/tproxy'),
	capture: resource<Capture>(CONFIGS + '/capture'),
	raw: resource<RawConfig>(CONFIGS + '/raw'),
	lists: resource<Lists>(CONFIGS + '/lists'),
	// The nodes are read with those of the SSH config and the rules that name each, and written with
	// the nodes they rename, see NodesChange.
	nodes: resource<Nodes, NodesChange>(CONFIGS + '/nodes')
};

export const configsApi = {
	getWebUI: sections.webUI.get,
	updateWebUI: sections.webUI.update,
	getNoProxy: sections.noProxy.get,
	updateNoProxy: sections.noProxy.update,
	getSystemProxy: sections.systemProxy.get,
	updateSystemProxy: sections.systemProxy.update,
	// Expands the copy commands of the settings, saved or not, as the tray would copy them for the
	// local HTTP proxy rule called rule, or for the system proxy's, else the first, without it.
	copyCommands: (systemProxy: SystemProxy, rule: string, signal?: AbortSignal) =>
		request<CopyCommands>(CONFIGS + '/system-proxy/copy-commands', {
			method: 'POST',
			body: { rule: rule || undefined, system_proxy: systemProxy },
			signal
		}),
	getIPLocation: sections.ipLocation.get,
	updateIPLocation: sections.ipLocation.update,
	// What the items that leave a field empty take for it, see DefaultSettings; not getDefaults, the defaults of the
	// absent fields of the settings.
	getDefaultSettings: sections.defaultSettings.get,
	updateDefaultSettings: sections.defaultSettings.update,
	getUDP: sections.udp.get,
	updateUDP: sections.udp.update,
	getDNS: sections.dns.get,
	updateDNS: sections.dns.update,
	getFakeIP: sections.fakeIP.get,
	updateFakeIP: sections.fakeIP.update,
	getIP: sections.ip.get,
	updateIP: sections.ip.update,
	getDefaults: (signal?: AbortSignal) => request<Defaults>(CONFIGS + '/defaults', { signal }),
	// Reads the hosts file of the system, whether the system_hosts of any DNS is on or not.
	getSystemHosts: (signal?: AbortSignal) =>
		request<SystemHosts>(CONFIGS + '/system-hosts', { signal }),
	getTUN: sections.tun.get,
	updateTUN: sections.tun.update,
	explainTUN: (tun: TUN, signal?: AbortSignal) =>
		request<TUNExplanation>(CONFIGS + '/tun/explain', { method: 'POST', body: tun, signal }),
	getCapture: sections.capture.get,
	updateCapture: sections.capture.update,
	// The share of the traffic between TUN and TPROXY as the config holds it, with the rules it is written out as.
	getCaptureShare: (signal?: AbortSignal) =>
		request<CaptureShare>(CONFIGS + '/capture/share', { signal }),
	// The rules a share would be written out as, unsaved.
	previewCaptureShare: (assign: CaptureAssign, signal?: AbortSignal) =>
		request<CaptureShare>(CONFIGS + '/capture/share/preview', {
			method: 'POST',
			body: assign,
			signal
		}),
	// Writes a share out: the mode and the rules of the TUN and TPROXY sections.
	updateCaptureShare: (assign: CaptureAssign, signal?: AbortSignal) =>
		request<null>(CONFIGS + '/capture/share', { method: 'PUT', body: assign, signal }),
	getTPROXY: sections.tproxy.get,
	updateTPROXY: sections.tproxy.update,
	explainTPROXY: (tproxy: TPROXY, signal?: AbortSignal) =>
		request<TPROXYExplanation>(CONFIGS + '/tproxy/explain', {
			method: 'POST',
			body: tproxy,
			signal
		}),
	listCompatibility: (signal?: AbortSignal) =>
		request<CompatibilityOption[]>(CONFIGS + '/compatibility', { signal }),
	// Turns the compatibility options it names on or off; the others keep their setting.
	updateCompatibility: (switches: Record<string, boolean>, signal?: AbortSignal) =>
		request<null>(CONFIGS + '/compatibility', { method: 'PUT', body: switches, signal }),
	getRaw: sections.raw.get,
	updateRaw: sections.raw.update,
	getNodes: sections.nodes.get,
	updateNodes: sections.nodes.update,
	getLists: sections.lists.get,
	updateLists: sections.lists.update,
	// How the lists run: what each holds and how its last read went.
	listStatus: (signal?: AbortSignal) =>
		request<ListStatus[] | null>(CONFIGS + '/lists/status', { signal }),
	// Reads the file of a list again, or starts a download of its URL.
	refreshList: (name: string, signal?: AbortSignal) =>
		request<null>(CONFIGS + '/lists/' + encodeURIComponent(name) + '/refresh', {
			method: 'POST',
			signal
		}),
	// How the hosts files of each DNS that has any run, by the name of the DNS.
	hostsFileStatus: (signal?: AbortSignal) =>
		request<ListStatus[] | null>(CONFIGS + '/dns/hosts-files/status', { signal }),
	// Reads the hosts files of a DNS again, or starts downloads of their URLs.
	refreshHostsFiles: (name: string, signal?: AbortSignal) =>
		request<null>(CONFIGS + '/dns/' + encodeURIComponent(name) + '/hosts-files/refresh', {
			method: 'POST',
			signal
		}),
	getRouting: (signal?: AbortSignal) => request<Routing>(CONFIGS + '/routing', { signal }),
	// The path a connection to an address takes along routes, saved or not; nothing is dialled.
	traceRoute: (
		trace: { routes: Route[]; address: string; network?: string; protocol?: string },
		signal?: AbortSignal
	) => request<RouteTrace>(CONFIGS + '/routes/trace', { method: 'POST', body: trace, signal }),
	status: (signal?: AbortSignal) => request<Status>(CONFIGS + '/status', { signal }),
	// Runs the proxy mode from the rule, or turns it off for '', as the tray does.
	selectMode: (mode: ModeName, rule: string, signal?: AbortSignal) =>
		request<null>(CONFIGS + '/modes/' + mode, { method: 'PUT', body: { rule }, signal }),
	// The language of the tray and the web UI; '' follows the system.
	selectLanguage: (language: string, signal?: AbortSignal) =>
		request<null>(CONFIGS + '/language', { method: 'PUT', body: { language }, signal }),
	// Installs the OS service that launches JumpWay at startup, or removes it, as the tray does.
	setStartup: (enabled: boolean, signal?: AbortSignal) =>
		request<null>(CONFIGS + '/startup', { method: 'PUT', body: { enabled }, signal }),
	listRules: (signal?: AbortSignal) => request<Rule[] | null>(CONFIGS + '/rules', { signal }),
	createRule: (rule: Rule, signal?: AbortSignal) =>
		request<null>(CONFIGS + '/rules', { method: 'POST', body: rule, signal }),
	getRule: (name: string, signal?: AbortSignal) => request<Rule>(rulePath(name), { signal }),
	updateRule: (name: string, rule: Rule, signal?: AbortSignal) =>
		request<null>(rulePath(name), { method: 'PUT', body: rule, signal }),
	deleteRule: (name: string, signal?: AbortSignal) =>
		request<null>(rulePath(name), { method: 'DELETE', signal })
};

export const statsApi = {
	get: (signal?: AbortSignal) => request<Snapshot>(STATS, { signal }),
	summary: (signal?: AbortSignal) => request<Summary>(STATS + '/summary', { signal }),
	reset: (signal?: AbortSignal) => request<null>(STATS, { method: 'DELETE', signal }),
	disconnect: (id: number, signal?: AbortSignal) =>
		request<null>(STATS + '/connections/' + id, { method: 'DELETE', signal })
};

export const processesApi = {
	get: (signal?: AbortSignal) => request<ProcessReport>(PROCESSES, { signal }),
	targets: (signal?: AbortSignal) => request<ObservedReport>(PROCESSES + '/targets', { signal })
};

export const geoApi = {
	lookup: (addresses: string[], signal?: AbortSignal) =>
		request<GeoResult>(GEO, { method: 'POST', body: { addresses }, signal }),
	sources: (signal?: AbortSignal) => request<GeoSources>(GEO + '/sources', { signal }),
	status: (signal?: AbortSignal) => request<GeoDatabaseStatus>(GEO + '/status', { signal })
};

export const diagnosticsApi = {
	vias: (signal?: AbortSignal) => request<ProbeVias>(DIAGNOSTICS + '/vias', { signal }),
	latency: (via: ProbeVia, url: string, signal?: AbortSignal) =>
		request<Latency>(DIAGNOSTICS + '/latency', {
			method: 'POST',
			body: { via, url },
			signal,
			timeoutMs: PROBE_TIMEOUT_MS
		}),
	exitIP: (via: ProbeVia, signal?: AbortSignal) =>
		request<ExitIP>(DIAGNOSTICS + '/ip', {
			method: 'POST',
			body: { via },
			signal,
			timeoutMs: PROBE_TIMEOUT_MS
		}),
	bandwidth: (
		via: ProbeVia,
		direction: Bandwidth['direction'],
		bytes: number,
		signal?: AbortSignal,
		url?: string
	) =>
		request<Bandwidth>(DIAGNOSTICS + '/bandwidth', {
			method: 'POST',
			body: url ? { via, direction, bytes, url } : { via, direction, bytes },
			signal,
			timeoutMs: BANDWIDTH_TIMEOUT_MS
		}),
	dns: (via: ProbeVia, signal?: AbortSignal) =>
		request<DNSLeak>(DIAGNOSTICS + '/dns', {
			method: 'POST',
			body: { via },
			signal,
			timeoutMs: PROBE_TIMEOUT_MS
		}),
	// regions, when given and not empty, are the regions whose address services to ask.
	exits: (via: ProbeVia, signal?: AbortSignal, regions?: readonly string[]) =>
		request<Exits>(DIAGNOSTICS + '/exits', {
			method: 'POST',
			body: regions?.length ? { via, regions } : { via },
			signal,
			timeoutMs: PROBE_TIMEOUT_MS
		}),
	ipv6: (via: ProbeVia, signal?: AbortSignal) =>
		request<IPv6Exit>(DIAGNOSTICS + '/ipv6', {
			method: 'POST',
			body: { via },
			signal,
			timeoutMs: PROBE_TIMEOUT_MS
		}),
	udp: (via: ProbeVia, signal?: AbortSignal) =>
		request<UDPTest>(DIAGNOSTICS + '/udp', {
			method: 'POST',
			body: { via },
			signal,
			timeoutMs: PROBE_TIMEOUT_MS
		})
};
