import { t } from './i18n.svelte';
import type { GeoLocation } from './types';

// The IP address in "1.2.3.4", "1.2.3.4:443", "[2001:db8::1]:443" or "2001:db8::1"; null for host
// names, so only addresses the server can locate are sent to it.
export function ipOf(address: string | undefined | null): string | null {
	if (!address) return null;
	let host = address.trim();
	const bracket = /^\[([^\]]+)\](?::\d+)?$/.exec(host);
	if (bracket) host = bracket[1];
	else if (/^[\d.]+:\d+$/.test(host)) host = host.slice(0, host.lastIndexOf(':'));
	if (/^\d{1,3}(\.\d{1,3}){3}$/.test(host)) {
		return host.split('.').every((part) => Number(part) <= 255) ? host : null;
	}
	// IPv6: hex groups and colons, possibly ending in a dotted IPv4 part or a zone.
	if (host.includes(':') && /^[0-9a-f:.]+(%[\w.-]+)?$/i.test(host)) return host;
	return null;
}

// The flag emoji of an ISO 3166-1 alpha-2 code, built from regional indicator symbols.
export function flagOf(country: string): string {
	if (!/^[A-Z]{2}$/.test(country)) return '';
	return String.fromCodePoint(...[...country].map((c) => 0x1f1e6 + c.charCodeAt(0) - 65));
}

const displayNames = new Map<string, Intl.DisplayNames | null>();

// The country's name in the UI language, or its code when the browser cannot name it.
export function countryName(country: string, language: string): string {
	let names = displayNames.get(language);
	if (names === undefined) {
		try {
			names = new Intl.DisplayNames([language === 'zh' ? 'zh-CN' : language], { type: 'region' });
		} catch {
			names = null;
		}
		displayNames.set(language, names);
	}
	try {
		return names?.of(country) ?? country;
	} catch {
		return country;
	}
}

// A DNS name worth resolving: letters, digits, "-" and "_" in dot-separated labels. URLs such as
// virtual://name are not.
const DNS_NAME = /^(?!-)[a-z0-9_-]{1,63}(?<!-)(\.(?!-)[a-z0-9_-]{1,63}(?<!-))*\.?$/i;

// The host in an address: its IP address (see ipOf), else its domain name in lower case; null for
// anything else.
export function hostOf(address: string | undefined | null): string | null {
	const ip = ipOf(address);
	if (ip) return ip;
	if (!address || /[/@\s]/.test(address.trim())) return null;
	const host = address.trim().replace(/:\d+$/, '');
	if (host.length > 253 || !DNS_NAME.test(host) || /^[\d.]+$/.test(host)) return null;
	return host.replace(/\.$/, '').toLowerCase();
}

// The port in "host:443", "1.2.3.4:443" or "[2001:db8::1]:443"; '' without one (a bare IPv6
// address has none).
export function portOf(address: string | undefined | null): string {
	if (!address) return '';
	const value = address.trim();
	const bracket = /^\[[^\]]+\]:(\d+)$/.exec(value);
	if (bracket) return bracket[1];
	if ((value.match(/:/g) ?? []).length !== 1) return '';
	return /:(\d+)$/.exec(value)?.[1] ?? '';
}

// The operator of a located address: its AS number and organisation; '' when unknown.
export const operatorOf = (location: GeoLocation | undefined): string =>
	location?.status === 'found' && location.asn
		? ['AS' + location.asn, location.org].filter(Boolean).join(' ')
		: '';

// What a tag says about a location: a non-public scope, a country and AS, and for a domain name the
// addresses it resolved to; '' when nothing is known.
export function describeLocation(location: GeoLocation | undefined, language: string): string {
	if (!location) return '';
	const parts: string[] = [];
	if (location.status === 'local' && location.scope && location.scope !== 'public')
		parts.push(t(`scopeHelp.${location.scope}`));
	if (location.status === 'found') {
		if (location.country) parts.push(countryName(location.country, language));
		if (location.asn) parts.push(['AS' + location.asn, location.org].filter(Boolean).join(' '));
	}
	if (location.status === 'failed')
		parts.push([t('geoFailed'), location.error].filter(Boolean).join(': '));
	if (location.names?.length) parts.unshift(t('namesHere', { names: location.names.join(', ') }));
	if (location.resolved?.length)
		return [
			t('resolvedHere', { ips: location.resolved.join(', ') }),
			...parts,
			t('resolvedHereNote')
		].join(' · ');
	return parts.join(' · ');
}

// Update intervals offered in Settings; '' follows each database's upstream schedule.
export const UPDATE_INTERVALS = ['', '6h', '12h', '24h', '72h', '168h', '720h'] as const;

export interface SourceGroup {
	provider: string;
	sources: string[];
}

// Source names grouped by their provider, the part before the first "-", in the order given.
// Names stay whole: providers publish databases of the same name.
export function sourceGroups(names: string[]): SourceGroup[] {
	const groups: SourceGroup[] = [];
	for (const name of names) {
		const cut = name.indexOf('-');
		const provider = cut > 0 ? name.slice(0, cut) : name;
		let group = groups.find((entry) => entry.provider === provider);
		if (!group) groups.push((group = { provider, sources: [] }));
		group.sources.push(name);
	}
	return groups;
}
