import { changedFields, type Changed } from './changedFields';
import { idleText, isHostPort, parseIdle, readLines } from './fields';
import type { MessageKey } from './i18n.svelte';
import { list } from './list';
import type { DNS, FakeIP, HostsEntry, Nullable } from './types';

// Where the DNS queries go, as the "Ask through" select gives it: the rule carrying the capture, this machine, or the
// way of a proxy rule. The values of the select cannot collide with the name of a rule.
export const VIA_CAPTURE = '';
export const VIA_DIRECT = 'direct';
export const viaRule = (name: string) => 'rule:' + name;
export const ruleOfVia = (via: string): string | null =>
	via.startsWith('rule:') ? via.slice('rule:'.length) : null;

// The global DNS settings as the Settings page edits them, unset fields filled with their defaults; the servers, the
// fake ranges and the fake filter are edited one per line, and the hosts one domain per line, see readHosts.
export interface DNSDraft {
	servers: string;
	via: string;
	idle: string;
	// 'on' answers the A and AAAA queries the entries capture with fake addresses, see FakeIP.
	fakeIP: '' | 'on';
	fakeRanges: string;
	fakeFilter: string;
	hosts: string;
	// 'on' answers the queries by the hosts file of the system too.
	systemHosts: '' | 'on';
}

export interface DNSErrors {
	dnsServers?: MessageKey;
	dnsIdle?: MessageKey;
	dnsFakeRanges?: MessageKey;
	dnsFakeFilter?: MessageKey;
	dnsHosts?: MessageKey;
}

type DNSReadResult = { ok: true; dns: DNS } | { ok: false; errors: DNSErrors };

// The servers of dns: its list, or else the one server of an earlier configuration, asked over TCP.
const storedServers = (dns: DNS | null | undefined): string[] =>
	list(dns?.servers).length ? list(dns?.servers) : dns?.server ? ['tcp://' + dns.server] : [];

const storedVia = (dns: DNS | null | undefined): string =>
	dns?.direct ? VIA_DIRECT : dns?.rule ? viaRule(dns.rule) : VIA_CAPTURE;

// A list of the stored fake_ip, or else that of the defaults.
const storedList = (value: string[] | null | undefined, fallback: string[] | null | undefined) =>
	list(value).length ? list(value) : list(fallback);

export const dnsDraftFrom = (dns: DNS | null | undefined, defaults: DNS = {}): DNSDraft => {
	const servers = storedServers(dns);
	return {
		servers: (servers.length ? servers : storedServers(defaults)).join('\n'),
		via: storedVia(dns),
		idle: idleText(dns?.idle || defaults.idle),
		fakeIP: dns?.fake_ip?.enabled ? 'on' : '',
		fakeRanges: storedList(dns?.fake_ip?.ranges, defaults.fake_ip?.ranges).join('\n'),
		fakeFilter: storedList(dns?.fake_ip?.filter, defaults.fake_ip?.filter).join('\n'),
		hosts: hostsText(dns?.hosts),
		systemHosts: dns?.system_hosts ? 'on' : ''
	};
};

// The hosts as the draft shows them: a line per domain, in order, then its addresses.
const hostsText = (hosts: DNS['hosts']): string =>
	Object.keys(hosts ?? {})
		.sort()
		.map((domain) => [domain, ...list(hosts?.[domain])].join(' '))
		.join('\n');

// The entries of a hosts file as the hosts of the draft show them: a line per domain, in the order of the file.
export const hostsEntriesText = (entries: Nullable<HostsEntry[]>): string =>
	list(entries)
		.map((entry) => [entry.domain, ...list(entry.addresses)].join(' '))
		.join('\n');

// isHostAddress tells an address of dns.hosts as far as its form goes: an IPv4 address, or an IPv6 one without a zone.
// The server checks the rest.
export function isHostAddress(value: string): boolean {
	if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(value))
		return value.split('.').every((part) => Number(part) <= 255);
	return /^[0-9a-fA-F:.]*:[0-9a-fA-F:.]*$/.test(value);
}

// readHosts reads the hosts of the draft: a line per domain and its addresses apart by spaces, as nas.lan 192.168.1.2,
// or a line of a hosts file, an address and its domains, as 192.168.1.2 nas.lan; "#" starts a comment. A domain is
// taken in lower case without its trailing dot, may be a pattern of the rules, as *.example.com, and gets the
// addresses of every line it is on, once each, in order. null when a line has no domain, no address or a domain that
// is not one.
export function readHosts(text: string): Record<string, string[]> | null {
	const hosts: Record<string, string[]> = {};
	for (const line of readLines(text)) {
		const fields = line.replace(/#.*/, '').trim().split(/\s+/).filter(Boolean);
		if (!fields.length) continue;
		const addresses = fields.filter(isHostAddress);
		const domains = fields
			.filter((field) => !isHostAddress(field))
			.map((domain) => domain.toLowerCase().replace(/\.$/, ''));
		if (!addresses.length || !domains.length) return null;
		if (!domains.every((domain) => domain !== '' && isFakeFilterDomain(domain))) return null;
		for (const domain of domains) {
			const known = (hosts[domain] ??= []);
			for (const address of addresses) if (!known.includes(address)) known.push(address);
		}
	}
	return hosts;
}

// isFakeRange tells a network as the Go config takes it for dns.fake_ip.ranges, as far as its form goes: an IPv4 or
// IPv6 address and its prefix length. The server checks the rest: that it is a network, its size and what it overlaps.
export function isFakeRange(value: string): boolean {
	const at = value.indexOf('/');
	if (at < 0 || !/^\d{1,3}$/.test(value.slice(at + 1))) return false;
	const address = value.slice(0, at);
	const bits = Number(value.slice(at + 1));
	if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(address))
		return bits <= 32 && address.split('.').every((part) => Number(part) <= 255);
	return /^[0-9a-fA-F:]*:[0-9a-fA-F:]*$/.test(address) && bits <= 128;
}

// The family of a range isFakeRange accepts.
const familyOf = (range: string) => (range.includes(':') ? 6 : 4);

// isFakeFilterDomain tells a domain of dns.fake_ip.filter as far as its form goes: a domain of the rules, with * for
// any characters. The server checks the rest.
export const isFakeFilterDomain = (value: string): boolean => !/[\s,/:@?#[\]]/.test(value);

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

// A list left empty stands for its default.
const orDefault = (values: string[], fallback: string[] | null | undefined) =>
	values.length ? values : list(fallback);

// An empty or 0 idle is the default; an invalid idle is kept as typed. An empty fake list is its default.
const normal = (draft: DNSDraft, defaults: DNS) => {
	const idle = parseIdle(draft.idle);
	return {
		servers: readLines(draft.servers).join('\n'),
		via: draft.via,
		idle: idle === null ? draft.idle.trim() : idle || (defaults.idle ?? 0),
		fakeIP: draft.fakeIP === 'on',
		fakeRanges: orDefault(readLines(draft.fakeRanges), defaults.fake_ip?.ranges),
		fakeFilter: orDefault(readLines(draft.fakeFilter), defaults.fake_ip?.filter),
		// Hosts that do not read are kept as typed; those that do as the server would show them.
		hosts: (() => {
			const hosts = readHosts(draft.hosts);
			return hosts === null ? draft.hosts.trim() : hostsText(hosts);
		})(),
		systemHosts: draft.systemHosts === 'on'
	};
};

export const dnsChanged = (draft: DNSDraft, defaults: DNS = {}): Changed<DNSDraft> =>
	changedFields(normal(draft, defaults), normal(dnsDraftFrom(null, defaults), defaults));

export function readDNS(draft: DNSDraft, defaults: DNS = {}): DNSReadResult {
	const errors: DNSErrors = {};
	const servers = readLines(draft.servers);
	if (!servers.every(isDNSServer)) errors.dnsServers = 'dnsServersInvalid';
	else if (new Set(servers).size !== servers.length) errors.dnsServers = 'dnsServersRepeated';
	const idle = parseIdle(draft.idle);
	if (idle === null) errors.dnsIdle = 'idleInvalid';
	const ranges = readLines(draft.fakeRanges);
	if (!ranges.every(isFakeRange)) errors.dnsFakeRanges = 'dnsFakeRangesInvalid';
	else if (new Set(ranges.map(familyOf)).size !== ranges.length)
		errors.dnsFakeRanges = 'dnsFakeRangesFamily';
	if (!readLines(draft.fakeFilter).every(isFakeFilterDomain))
		errors.dnsFakeFilter = 'dnsFakeFilterInvalid';
	const hosts = readHosts(draft.hosts);
	if (hosts === null) errors.dnsHosts = 'dnsHostsInvalid';
	if (Object.keys(errors).length) return { ok: false, errors };
	const changed = dnsChanged(draft, defaults);
	const fields = normal(draft, defaults);
	const dns: DNS = {};
	if (changed.servers && servers.length) dns.servers = servers;
	const rule = ruleOfVia(draft.via);
	if (rule) dns.rule = rule;
	if (draft.via === VIA_DIRECT) dns.direct = true;
	if (changed.idle && idle) dns.idle = idle;
	// The ranges and the filter are kept while fake IP is off, for it to be turned on again as it was.
	const fake: FakeIP = {};
	if (fields.fakeIP) fake.enabled = true;
	if (changed.fakeRanges && fields.fakeRanges.length) fake.ranges = fields.fakeRanges;
	if (changed.fakeFilter && fields.fakeFilter.length) fake.filter = fields.fakeFilter;
	if (Object.keys(fake).length) dns.fake_ip = fake;
	if (hosts && Object.keys(hosts).length) dns.hosts = hosts;
	if (fields.systemHosts) dns.system_hosts = true;
	return { ok: true, dns };
}

export const dnsSnapshot = (draft: DNSDraft, defaults: DNS = {}): string =>
	JSON.stringify(normal(draft, defaults));
