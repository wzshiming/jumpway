import { changedFields, type Changed } from './changedFields';
import { idleText, isHostPort, parseIdle, readLines } from './fields';
import type { MessageKey } from './i18n.svelte';
import { list } from './list';
import type { DNS } from './types';

// Where the DNS queries go, as the "Ask through" select gives it: the rule carrying the capture, this machine, or the
// way of a proxy rule. The values of the select cannot collide with the name of a rule.
export const VIA_CAPTURE = '';
export const VIA_DIRECT = 'direct';
export const viaRule = (name: string) => 'rule:' + name;
export const ruleOfVia = (via: string): string | null =>
	via.startsWith('rule:') ? via.slice('rule:'.length) : null;

// How JumpWay serves the queries, as the "Mode" select gives it: '' answers them, asking the server each was sent to
// over TCP, the default that a stored tcp is too; udp answers them, asking that server over UDP; pass leaves them
// alone, and takes no other setting.
export type DNSMode = '' | 'udp' | 'pass';

// The global DNS settings as the Settings page edits them, unset fields filled with their defaults; the servers are
// edited one per line. In pass mode the other fields keep their drafts, for a change of mode to bring them back, but
// are not saved.
export interface DNSDraft {
	mode: DNSMode;
	servers: string;
	via: string;
	idle: string;
}

export interface DNSErrors {
	dnsServers?: MessageKey;
	dnsIdle?: MessageKey;
}

type DNSReadResult = { ok: true; dns: DNS } | { ok: false; errors: DNSErrors };

// The servers of dns: its list, or else the one server of an earlier configuration, asked over TCP.
const storedServers = (dns: DNS | null | undefined): string[] =>
	list(dns?.servers).length ? list(dns?.servers) : dns?.server ? ['tcp://' + dns.server] : [];

const storedVia = (dns: DNS | null | undefined): string =>
	dns?.direct ? VIA_DIRECT : dns?.rule ? viaRule(dns.rule) : VIA_CAPTURE;

const storedMode = (dns: DNS | null | undefined): DNSMode =>
	dns?.mode === 'udp' || dns?.mode === 'pass' ? dns.mode : '';

export const dnsDraftFrom = (dns: DNS | null | undefined, defaults: DNS = {}): DNSDraft => {
	const servers = storedServers(dns);
	return {
		mode: storedMode(dns),
		servers: (servers.length ? servers : storedServers(defaults)).join('\n'),
		via: storedVia(dns),
		idle: idleText(dns?.idle || defaults.idle)
	};
};

// A host alone, of a server whose scheme gives the port: a name or an IPv4 address, or an IPv6 one in brackets.
const isHost = (value: string): boolean =>
	/^\[[^\]]*:[^\]]*\]$/.test(value) || /^[^:[\]]+$/.test(value);

// An IP host as the Go config takes it, an IPv6 one in brackets.
const isIP = (host: string): boolean =>
	/^\d{1,3}(?:\.\d{1,3}){3}$/.test(host) || /^\[[0-9a-fA-F:.]*:[0-9a-fA-F:.]*\]$/.test(host);

// The host of host:port or of a host alone.
const hostOf = (hostPort: string): string =>
	isHostPort(hostPort) ? hostPort.slice(0, hostPort.lastIndexOf(':')) : hostPort;

// isDNSServer tells a server the Go config.ParseDNSServer accepts: host[:port] or udp://host[:port], DNS over UDP to
// an IP, tcp://host[:port], DNS over TCP, or tls://host[:port][?sni=name], DNS over TLS.
export function isDNSServer(value: string): boolean {
	const at = value.indexOf('://');
	if (at < 0) return (isHostPort(value) || isHost(value)) && isIP(hostOf(value));
	const scheme = value.slice(0, at);
	if (scheme !== 'udp' && scheme !== 'tcp' && scheme !== 'tls') return false;
	const rest = value.slice(at + 3);
	const mark = rest.indexOf('?');
	const hostPort = mark < 0 ? rest : rest.slice(0, mark);
	if (/[/@#]/.test(hostPort) || !(isHostPort(hostPort) || isHost(hostPort))) return false;
	if (scheme === 'udp' && !isIP(hostOf(hostPort))) return false;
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

// An empty or 0 idle is the default; an invalid idle is kept as typed.
const normal = (draft: DNSDraft, defaults: DNS) => {
	const idle = parseIdle(draft.idle);
	return {
		mode: draft.mode,
		servers: readLines(draft.servers).join('\n'),
		via: draft.via,
		idle: idle === null ? draft.idle.trim() : idle || (defaults.idle ?? 0)
	};
};

export const dnsChanged = (draft: DNSDraft, defaults: DNS = {}): Changed<DNSDraft> =>
	changedFields(normal(draft, defaults), normal(dnsDraftFrom(null, defaults), defaults));

export function readDNS(draft: DNSDraft, defaults: DNS = {}): DNSReadResult {
	if (draft.mode === 'pass') return { ok: true, dns: { mode: 'pass' } };
	const errors: DNSErrors = {};
	const servers = readLines(draft.servers);
	if (!servers.every(isDNSServer)) errors.dnsServers = 'dnsServersInvalid';
	else if (new Set(servers).size !== servers.length) errors.dnsServers = 'dnsServersRepeated';
	const idle = parseIdle(draft.idle);
	if (idle === null) errors.dnsIdle = 'idleInvalid';
	if (Object.keys(errors).length) return { ok: false, errors };
	const changed = dnsChanged(draft, defaults);
	const dns: DNS = {};
	if (draft.mode) dns.mode = draft.mode;
	if (changed.servers && servers.length) dns.servers = servers;
	const rule = ruleOfVia(draft.via);
	if (rule) dns.rule = rule;
	if (draft.via === VIA_DIRECT) dns.direct = true;
	if (changed.idle && idle) dns.idle = idle;
	return { ok: true, dns };
}

// In pass mode the other fields are not saved, so they make no difference.
export const dnsSnapshot = (draft: DNSDraft, defaults: DNS = {}): string =>
	JSON.stringify(draft.mode === 'pass' ? { mode: draft.mode } : normal(draft, defaults));
