import { changedFields, type Changed } from './defaults';
import { text } from './format';
import type { MessageKey } from './i18n/en';
import { idleText, isHostPort, parseIdle } from './ruleEditor';
import type { DNS } from './types';

// The global DNS settings as the Settings page edits them, unset fields filled with their defaults.
export interface DNSDraft {
	mode: NonNullable<DNS['mode']> | '';
	server: string;
	idle: string;
	// The one IP family the answers keep: ipv4 sets disable_ipv6 and ipv6 disable_ipv4; '' keeps both.
	family: 'ipv4' | 'ipv6' | '';
}

export interface DNSErrors {
	dnsServer?: MessageKey;
	dnsIdle?: MessageKey;
}

export type DNSReadResult = { ok: true; dns: DNS } | { ok: false; errors: DNSErrors };

const familyOf = (dns: DNS | null | undefined): DNSDraft['family'] =>
	dns?.disable_ipv6 && !dns.disable_ipv4
		? 'ipv4'
		: dns?.disable_ipv4 && !dns.disable_ipv6
			? 'ipv6'
			: '';

export const dnsDraftFrom = (dns: DNS | null | undefined, defaults: DNS = {}): DNSDraft => ({
	mode: dns?.mode ?? defaults.mode ?? '',
	server: text(dns?.server ?? defaults.server),
	idle: idleText(dns?.idle || defaults.idle),
	family: dns?.disable_ipv4 || dns?.disable_ipv6 ? familyOf(dns) : familyOf(defaults)
});

// An empty mode is tcp, an empty or 0 idle the default; an invalid idle is kept as typed.
const normal = (draft: DNSDraft, defaults: DNS) => {
	const idle = parseIdle(draft.idle);
	return {
		mode: draft.mode || 'tcp',
		server: draft.server.trim(),
		idle: idle === null ? draft.idle.trim() : idle || (defaults.idle ?? 0),
		family: draft.family
	};
};

export const dnsChanged = (draft: DNSDraft, defaults: DNS = {}): Changed<DNSDraft> =>
	changedFields<DNSDraft>(normal(draft, defaults), normal(dnsDraftFrom(null, defaults), defaults));

// DNS mode udp disables the tcp-only fields, the family among them; their drafts are kept but neither read nor checked.
export function readDNS(draft: DNSDraft, defaults: DNS = {}): DNSReadResult {
	const errors: DNSErrors = {};
	const tcp = draft.mode !== 'udp';
	const server = tcp ? draft.server.trim() : '';
	if (server && !isHostPort(server)) errors.dnsServer = 'dnsServerInvalid';
	const idle = tcp ? parseIdle(draft.idle) : 0;
	if (idle === null) errors.dnsIdle = 'idleInvalid';
	if (Object.keys(errors).length) return { ok: false, errors };
	const changed = dnsChanged(draft, defaults);
	const dns: DNS = {};
	if (changed.mode && draft.mode) dns.mode = draft.mode;
	if (changed.server && server) dns.server = server;
	if (changed.idle && idle) dns.idle = idle;
	if (tcp && changed.family && draft.family === 'ipv4') dns.disable_ipv6 = true;
	if (tcp && changed.family && draft.family === 'ipv6') dns.disable_ipv4 = true;
	return { ok: true, dns };
}

export const dnsSnapshot = (draft: DNSDraft, defaults: DNS = {}): string =>
	JSON.stringify(normal(draft, defaults));
