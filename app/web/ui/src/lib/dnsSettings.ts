import { idleText, isHostPort, parseIdle, readLines } from './fields';
import type { MessageKey } from './i18n.svelte';
import { list } from './list';
import { isFakeFilterDomain } from './fakeIPSettings';
import { hostsFileOf, sourceDraftFrom, sourceError, type SourceDraft } from './listsSettings';
import type { DNS, DNSChange, DNSGroup, HostsEntry, Nullable } from './types';

// Where the queries of a DNS go, as the "Ask through" select gives it: the way of the rule that uses it, the one
// carrying the capture or the one that resolves by it, this machine, or the way of a proxy rule. The values of the
// select cannot collide with the name of a rule.
export const VIA_OWN = '';
export const VIA_DIRECT = 'direct';
export const viaRule = (name: string) => 'rule:' + name;
export const ruleOfVia = (via: string): string | null =>
	via.startsWith('rule:') ? via.slice('rule:'.length) : null;

// The DNS settings as the Settings page edits them: the DNS, a row each, one of which may be the default.
export interface DNSDraft {
	groups: DNSGroupDraft[];
}

export interface DNSErrors {
	// The errors of the rows, by id.
	dnsGroups?: DNSGroupsErrors;
}

type DNSReadResult = { ok: true; dns: DNSChange } | { ok: false; errors: DNSErrors };

export const dnsDraftFrom = (dns: DNS | null | undefined): DNSDraft => ({
	groups: dnsGroupsDraftFrom(dns?.groups)
});

// Hosts that do not read are kept as typed; those that do as the server would show them.
const normalHosts = (text: string): string => {
	const hosts = readHosts(text);
	return hosts === null ? text.trim() : hostsText(hosts);
};

// The hosts as the draft shows them: a line per domain, in order, then its addresses.
const hostsText = (hosts: DNSGroup['hosts']): string =>
	Object.keys(hosts ?? {})
		.sort()
		.map((domain) => [domain, ...list(hosts?.[domain])].join(' '))
		.join('\n');

// The entries of a hosts file as the hosts of the draft show them: a line per domain, in the order of the file.
export const hostsEntriesText = (entries: Nullable<HostsEntry[]>): string =>
	list(entries)
		.map((entry) => [entry.domain, ...list(entry.addresses)].join(' '))
		.join('\n');

// isHostAddress tells an address of the hosts of a DNS as far as its form goes: an IPv4 address, or an IPv6 one without a zone.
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

export function readDNS(draft: DNSDraft): DNSReadResult {
	const groups = readDNSGroups(draft.groups);
	if (!groups.ok) return { ok: false, errors: { dnsGroups: groups.errors } };
	const dns: DNSChange = {};
	if (groups.groups.length) dns.groups = groups.groups;
	if (Object.keys(groups.renamed).length) dns.renamed = groups.renamed;
	return { ok: true, dns };
}

export const dnsSnapshot = (draft: DNSDraft): string =>
	JSON.stringify({ groups: dnsGroupsNormal(draft.groups) });

// The DNS, its groups, as the DNS settings edit them: one row per DNS, in the order of the config.

export interface DNSGroupDraft {
	// Keys the row while its name is typed.
	id: number;
	// The name the config has the group by; null for a group added here. A save renames the group from it, which the
	// rules that name the group follow.
	from: string | null;
	name: string;
	// The DNS the captured queries are answered by when an entry names none; one row at most is.
	isDefault: boolean;
	// One per line; none asks the server each captured query was sent to.
	servers: string;
	via: string;
	idle: string;
	// The hosts, one domain per line, see readHosts, and 'on' for the hosts file of the system.
	hosts: string;
	// The hosts files, files or URLs, answering after the hosts.
	hostsFiles: SourceDraft[];
	systemHosts: '' | 'on';
}

export interface DNSGroupErrors {
	name?: MessageKey;
	servers?: MessageKey;
	idle?: MessageKey;
	hosts?: MessageKey;
	// Of the file or the URL of each hosts file, by SourceDraft.id.
	hostsFiles?: Record<number, MessageKey>;
}

// The errors of the rows, by id.
export type DNSGroupsErrors = Record<number, DNSGroupErrors>;

let sequence = 0;

export const newDNSGroupDraft = (): DNSGroupDraft => ({
	id: ++sequence,
	from: null,
	name: '',
	isDefault: false,
	servers: '',
	via: VIA_OWN,
	idle: '',
	hosts: '',
	hostsFiles: [],
	systemHosts: ''
});

export const dnsGroupDraftFrom = (group: DNSGroup): DNSGroupDraft => ({
	id: ++sequence,
	from: group.name,
	name: group.name,
	isDefault: !!group.default,
	servers: list(group.servers).join('\n'),
	via: group.direct ? VIA_DIRECT : group.rule ? viaRule(group.rule) : VIA_OWN,
	idle: idleText(group.idle),
	hosts: hostsText(group.hosts),
	hostsFiles: list(group.hosts_files).map((file, index) => sourceDraftFrom(file, index)),
	systemHosts: group.system_hosts ? 'on' : ''
});

export const dnsGroupsDraftFrom = (groups: DNSGroup[] | null | undefined): DNSGroupDraft[] =>
	list(groups).map(dnsGroupDraftFrom);

// The rows as they would be saved, for the dirty check: their ids and the names they had are layout, not content.
export const dnsGroupsNormal = (drafts: readonly DNSGroupDraft[]) =>
	drafts.map((draft) => ({
		name: draft.name,
		isDefault: draft.isDefault,
		servers: readLines(draft.servers),
		via: draft.via,
		idle: parseIdle(draft.idle) ?? draft.idle,
		hosts: normalHosts(draft.hosts),
		hostsFiles: draft.hostsFiles.map(hostsFileOf),
		systemHosts: draft.systemHosts === 'on'
	}));

export type DNSGroupsReadResult =
	| { ok: true; groups: DNSGroup[]; renamed: Record<string, string> }
	| { ok: false; errors: DNSGroupsErrors };

// Reads the rows as Validate checks dns.groups: each named, once, without spaces around its name, its servers each once,
// a whole number of seconds and hosts that read; renamed maps the name each group renamed had to its name now.
export function readDNSGroups(drafts: readonly DNSGroupDraft[]): DNSGroupsReadResult {
	const errors: DNSGroupsErrors = {};
	const mark = (
		draft: DNSGroupDraft,
		field: Exclude<keyof DNSGroupErrors, 'hostsFiles'>,
		key: MessageKey
	) => ((errors[draft.id] ??= {})[field] = key);
	const names = new Set<string>();
	const groups: DNSGroup[] = [];
	const renamed: Record<string, string> = {};
	for (const draft of drafts) {
		const name = draft.name;
		if (!name.trim()) mark(draft, 'name', 'dnsGroupNameRequired');
		else if (name.trim() !== name) mark(draft, 'name', 'dnsGroupNameSpaces');
		else if (names.has(name)) mark(draft, 'name', 'dnsGroupNameTaken');
		names.add(name);
		const servers = readLines(draft.servers);
		if (!servers.every(isDNSServer)) mark(draft, 'servers', 'dnsServersInvalid');
		else if (new Set(servers).size !== servers.length) mark(draft, 'servers', 'dnsServersRepeated');
		const idle = parseIdle(draft.idle);
		if (idle === null) mark(draft, 'idle', 'idleInvalid');
		const hosts = readHosts(draft.hosts);
		if (hosts === null) mark(draft, 'hosts', 'dnsHostsInvalid');
		for (const file of draft.hostsFiles) {
			const error = sourceError(file);
			if (error) ((errors[draft.id] ??= {}).hostsFiles ??= {})[file.id] = error;
		}
		const group: DNSGroup = { name };
		if (draft.isDefault) group.default = true;
		group.servers = servers;
		const rule = ruleOfVia(draft.via);
		if (rule) group.rule = rule;
		else if (draft.via === VIA_DIRECT) group.direct = true;
		if (idle) group.idle = idle;
		if (hosts && Object.keys(hosts).length) group.hosts = hosts;
		if (draft.hostsFiles.length) group.hosts_files = draft.hostsFiles.map(hostsFileOf);
		if (draft.systemHosts === 'on') group.system_hosts = true;
		groups.push(group);
		if (draft.from !== null && draft.from !== name) renamed[draft.from] = name;
	}
	if (Object.keys(errors).length) return { ok: false, errors };
	return { ok: true, groups, renamed };
}
