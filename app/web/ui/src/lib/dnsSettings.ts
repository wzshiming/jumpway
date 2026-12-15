import { changedFields, type Changed } from './defaults';
import type { MessageKey } from './i18n/en';
import { idleText, isHostPort, parseIdle } from './ruleEditor';
import { readLines } from './settings';
import { list, type DNS } from './types';

// The global DNS settings as the Settings page edits them, unset fields filled with their defaults; the servers are
// edited one per line.
export interface DNSDraft {
	mode: NonNullable<DNS['mode']> | '';
	servers: string;
	idle: string;
}

export interface DNSErrors {
	dnsServers?: MessageKey;
	dnsIdle?: MessageKey;
}

export type DNSReadResult = { ok: true; dns: DNS } | { ok: false; errors: DNSErrors };

// The servers of dns: its list, or else the one server of a configuration written before the list.
const storedServers = (dns: DNS | null | undefined): string[] =>
	list(dns?.servers).length ? list(dns?.servers) : dns?.server ? [dns.server] : [];

export const dnsDraftFrom = (dns: DNS | null | undefined, defaults: DNS = {}): DNSDraft => {
	const servers = storedServers(dns);
	return {
		mode: dns?.mode ?? defaults.mode ?? '',
		servers: (servers.length ? servers : storedServers(defaults)).join('\n'),
		idle: idleText(dns?.idle || defaults.idle)
	};
};

// A host alone, of a server whose scheme gives the port: a name or an IPv4 address, or an IPv6 one in brackets.
const isHost = (value: string): boolean =>
	/^\[[^\]]*:[^\]]*\]$/.test(value) || /^[^:[\]]+$/.test(value);

// isDNSServer tells a server the Go config.ParseDNSServer accepts: host:port or tcp://host[:port], DNS over TCP, or
// tls://host[:port][?sni=name], DNS over TLS.
export function isDNSServer(value: string): boolean {
	const at = value.indexOf('://');
	if (at < 0) return isHostPort(value);
	const scheme = value.slice(0, at);
	if (scheme !== 'tcp' && scheme !== 'tls') return false;
	const rest = value.slice(at + 3);
	const mark = rest.indexOf('?');
	const hostPort = mark < 0 ? rest : rest.slice(0, mark);
	if (/[/@#]/.test(hostPort) || !(isHostPort(hostPort) || isHost(hostPort))) return false;
	if (mark < 0 || mark === rest.length - 1) return true;
	if (scheme !== 'tls') return false;
	const params = new URLSearchParams(rest.slice(mark + 1));
	const names = params.getAll('sni');
	return (
		[...params.keys()].every((key) => key === 'sni') &&
		names.length === 1 &&
		names[0] !== '' &&
		names[0].trim() === names[0]
	);
}

// An empty mode is tcp, an empty or 0 idle the default; an invalid idle is kept as typed.
const normal = (draft: DNSDraft, defaults: DNS) => {
	const idle = parseIdle(draft.idle);
	return {
		mode: draft.mode || 'tcp',
		servers: readLines(draft.servers).join('\n'),
		idle: idle === null ? draft.idle.trim() : idle || (defaults.idle ?? 0)
	};
};

export const dnsChanged = (draft: DNSDraft, defaults: DNS = {}): Changed<DNSDraft> =>
	changedFields<DNSDraft>(normal(draft, defaults), normal(dnsDraftFrom(null, defaults), defaults));

// DNS mode udp disables the tcp-only fields; their drafts are kept but neither read nor checked.
export function readDNS(draft: DNSDraft, defaults: DNS = {}): DNSReadResult {
	const errors: DNSErrors = {};
	const tcp = draft.mode !== 'udp';
	const servers = tcp ? readLines(draft.servers) : [];
	if (!servers.every(isDNSServer)) errors.dnsServers = 'dnsServersInvalid';
	else if (new Set(servers).size !== servers.length) errors.dnsServers = 'dnsServersRepeated';
	const idle = tcp ? parseIdle(draft.idle) : 0;
	if (idle === null) errors.dnsIdle = 'idleInvalid';
	if (Object.keys(errors).length) return { ok: false, errors };
	const changed = dnsChanged(draft, defaults);
	const dns: DNS = {};
	if (changed.mode && draft.mode) dns.mode = draft.mode;
	if (changed.servers && servers.length) dns.servers = servers;
	if (changed.idle && idle) dns.idle = idle;
	return { ok: true, dns };
}

export const dnsSnapshot = (draft: DNSDraft, defaults: DNS = {}): string =>
	JSON.stringify(normal(draft, defaults));
