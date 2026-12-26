import { downloadChoice, downloadFields } from './downloads';
import { parsePort, readLines } from './fields';
import { list } from './list';
import type { Address, DefaultSettings, GeoSources, IPLocation, NoProxy } from './types';

// The web UI, no-proxy, IP location and default settings as the Settings page edits them.

// The web UI address and no-proxy lists of the configuration JumpWay writes on its first start
// (settings/config.yaml, embedded in the binary): what the reset buttons of those fields put back.
export const DEFAULT_WEB_UI = { host: '127.0.0.1', port: '1088' } as const;
export const DEFAULT_NO_PROXY = {
	list: [
		'127.0.0.0/8',
		'::1',
		'localhost',
		'*.local',
		'10.0.0.0/8',
		'172.16.0.0/12',
		'192.168.0.0/16',
		'169.254.0.0/16',
		'fe80::/10',
		'fc00::/7'
	],
	from_env: ['NO_PROXY', 'no_proxy'],
	from_file: []
} as const;

// Where the web UI listens, the port kept as typed.
export interface WebUIDraft {
	host: string;
	port: string;
}

export interface WebUIErrors {
	port?: boolean;
}

type WebUIReadResult = { ok: true; address: Address } | { ok: false; errors: WebUIErrors };

export const webUIDraftFrom = (stored: Address): WebUIDraft => ({
	host: stored.host ?? '',
	port: String(stored.port ?? 0)
});

export function readWebUI(draft: WebUIDraft): WebUIReadResult {
	const port = parsePort(draft.port);
	return port === null
		? { ok: false, errors: { port: true } }
		: { ok: true, address: { host: draft.host.trim(), port } };
}

export const webUISnapshot = (draft: WebUIDraft): string =>
	JSON.stringify({ host: draft.host.trim(), port: draft.port.trim() });

// The no-proxy lists, one entry per line.
export type NoProxyDraft = Record<keyof typeof DEFAULT_NO_PROXY, string>;

export const noProxyDraftFrom = (stored: NoProxy): NoProxyDraft => ({
	list: list(stored.list).join('\n'),
	from_env: list(stored.from_env).join('\n'),
	from_file: list(stored.from_file).join('\n')
});

export const readNoProxy = (draft: NoProxyDraft): NoProxy => ({
	list: readLines(draft.list),
	from_env: readLines(draft.from_env),
	from_file: readLines(draft.from_file)
});

export const noProxySnapshot = (draft: NoProxyDraft): string => JSON.stringify(readNoProxy(draft));

export interface IPLocationDraft {
	enabled: boolean;
	resolveProxyHosts: boolean;
	resolveDomains: boolean;
	country: string;
	asn: string;
	interval: string;
	// How the databases are downloaded, see DOWNLOAD_DEFAULT: as the download rule of the defaults says, directly, or
	// through a proxy rule of their own.
	download: string;
}

export const ipLocationDraftFrom = (stored: IPLocation, sources: GeoSources): IPLocationDraft => ({
	enabled: !stored.disabled,
	resolveProxyHosts: stored.resolve_proxy_hosts !== false,
	resolveDomains: stored.resolve_domains !== false,
	country: stored.country_source || sources.default_country,
	asn: stored.asn_source || sources.default_asn,
	interval: stored.update_interval ?? '',
	download: downloadChoice(stored)
});

// Defaults are saved as empty fields, so the config keeps following them.
export function readIPLocation(draft: IPLocationDraft, sources: GeoSources): IPLocation {
	const body: IPLocation = {};
	if (!draft.enabled) body.disabled = true;
	if (draft.country && draft.country !== sources.default_country)
		body.country_source = draft.country;
	if (draft.asn && draft.asn !== sources.default_asn) body.asn_source = draft.asn;
	if (draft.interval) body.update_interval = draft.interval;
	Object.assign(body, downloadFields(draft.download));
	if (!draft.resolveProxyHosts) body.resolve_proxy_hosts = false;
	if (!draft.resolveDomains) body.resolve_domains = false;
	return body;
}

export const ipLocationSnapshot = (draft: IPLocationDraft, sources: GeoSources): string =>
	JSON.stringify(readIPLocation(draft, sources));

// The defaults of the configuration, which the items that leave a field empty follow: the proxy rule the downloads
// go through, '' downloading them directly, and how often the URLs of the lists and the hosts files are downloaded
// again, '' being a day. Neither is saved empty, see DefaultSettings.
export interface DefaultsDraft {
	downloadRule: string;
	updateInterval: string;
}

export const defaultsDraftFrom = (stored: DefaultSettings | null): DefaultsDraft => ({
	downloadRule: stored?.download_rule ?? '',
	updateInterval: stored?.update_interval ?? ''
});

export function readDefaults(draft: DefaultsDraft): DefaultSettings {
	const body: DefaultSettings = {};
	if (draft.downloadRule) body.download_rule = draft.downloadRule;
	if (draft.updateInterval) body.update_interval = draft.updateInterval;
	return body;
}

export const defaultsSnapshot = (draft: DefaultsDraft): string =>
	JSON.stringify(readDefaults(draft));
