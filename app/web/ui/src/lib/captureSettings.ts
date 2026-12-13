import { changedFields, type Changed } from './defaults';
import { text } from './format';
import type { MessageKey } from './i18n/en';
import { readLines } from './settings';
import { list, type Nullable, type TPROXY, type TUN } from './types';

// The global TUN and TPROXY settings as the Settings page edits them, unset fields filled with their
// defaults. Lists are edited one entry per line; the server checks the addresses, IPs, CIDRs and rules.
export interface TUNDraft {
	name: string;
	addresses: string;
	mtu: string;
	routes: string;
	exclude: string;
	include: string;
	// 'on' takes the routes even where a narrower route of the main table, a LAN's or a VPN's, would keep them.
	strictRoutes: '' | 'on';
}

export interface TPROXYDraft {
	backend: NonNullable<TPROXY['backend']> | '';
	// One rule per line, in the order they apply.
	rules: string;
	// One set per line: its name, =, then its IPs and CIDRs separated by commas or spaces.
	sets: string;
}

export interface TUNErrors {
	tunMTU?: MessageKey;
}

export interface TPROXYErrors {
	tproxySets?: MessageKey;
}

export type TUNReadResult = { ok: true; tun: TUN } | { ok: false; errors: TUNErrors };
export type TPROXYReadResult = { ok: true; tproxy: TPROXY } | { ok: false; errors: TPROXYErrors };

const lines = (values: string[] | null | undefined) => list(values).join('\n');
const stored = <T>(value: T[] | null | undefined, fallback: T[] | null | undefined) =>
	list(value).length ? list(value) : list(fallback);
// A list left empty stands for its default.
const orDefault = (values: string[], fallback: string[] | null | undefined) =>
	values.length ? values : list(fallback);

const setLines = (sets: Nullable<Record<string, Nullable<string[]>>>) =>
	Object.keys(sets ?? {})
		.sort()
		.map((name) => `${name} = ${list(sets?.[name]).join(', ')}`)
		.join('\n');

export const tunDraftFrom = (tun: TUN | null | undefined, defaults: TUN = {}): TUNDraft => ({
	name: text(tun?.name || defaults.name),
	addresses: lines(stored(tun?.addresses, defaults.addresses)),
	mtu: text(tun?.mtu || defaults.mtu || ''),
	routes: lines(stored(tun?.routes, defaults.routes)),
	exclude: lines(stored(tun?.exclude, defaults.exclude)),
	include: lines(stored(tun?.include, defaults.include)),
	strictRoutes: (tun?.strict_routes ?? defaults.strict_routes) ? 'on' : ''
});

export const tproxyDraftFrom = (
	tproxy: TPROXY | null | undefined,
	defaults: TPROXY = {}
): TPROXYDraft => ({
	backend: tproxy?.backend ?? defaults.backend ?? '',
	rules: lines(stored(tproxy?.rules, defaults.rules)),
	sets: setLines(Object.keys(tproxy?.sets ?? {}).length ? tproxy?.sets : defaults.sets)
});

// '' is 0, the default; anything else must be a whole number from 1280 to 65535.
export function parseMTU(value: string): number | null {
	const trimmed = value.trim();
	if (!trimmed) return 0;
	if (!/^\d+$/.test(trimmed)) return null;
	const mtu = Number(trimmed);
	return mtu >= 1280 && mtu <= 65535 ? mtu : null;
}

// Each non-blank line is name = IPs and CIDRs; null when a line is not, or names a set twice.
export function parseSets(value: string): Record<string, string[]> | null {
	const sets: Record<string, string[]> = {};
	for (const line of readLines(value)) {
		const at = line.indexOf('=');
		if (at < 0) return null;
		const name = line.slice(0, at).trim();
		const networks = line
			.slice(at + 1)
			.split(/[\s,]+/)
			.filter(Boolean);
		if (!name || !networks.length || Object.hasOwn(sets, name)) return null;
		sets[name] = networks;
	}
	return sets;
}

const sortedSets = (sets: Record<string, string[]>) =>
	Object.keys(sets)
		.sort()
		.map((name) => [name, sets[name]]);

// Empty fields stand for their defaults; whitespace and blank lines change nothing.
const tunNormal = (draft: TUNDraft, defaults: TUN) => {
	const mtu = parseMTU(draft.mtu);
	return {
		name: draft.name.trim() || text(defaults.name),
		addresses: orDefault(readLines(draft.addresses), defaults.addresses),
		mtu: mtu === null ? draft.mtu.trim() : mtu || (defaults.mtu ?? 0),
		routes: orDefault(readLines(draft.routes), defaults.routes),
		exclude: orDefault(readLines(draft.exclude), defaults.exclude),
		include: orDefault(readLines(draft.include), defaults.include),
		strictRoutes: draft.strictRoutes === 'on'
	};
};

const tproxyNormal = (draft: TPROXYDraft, defaults: TPROXY) => {
	const sets = parseSets(draft.sets);
	return {
		backend: draft.backend || text(defaults.backend),
		rules: orDefault(readLines(draft.rules), defaults.rules),
		sets: sets ? sortedSets(sets) : readLines(draft.sets)
	};
};

export const tunChanged = (draft: TUNDraft, defaults: TUN = {}): Changed<TUNDraft> =>
	changedFields<TUNDraft>(
		tunNormal(draft, defaults),
		tunNormal(tunDraftFrom(null, defaults), defaults)
	);

export const tproxyChanged = (draft: TPROXYDraft, defaults: TPROXY = {}): Changed<TPROXYDraft> =>
	changedFields<TPROXYDraft>(
		tproxyNormal(draft, defaults),
		tproxyNormal(tproxyDraftFrom(null, defaults), defaults)
	);

export function readTUN(draft: TUNDraft, defaults: TUN = {}): TUNReadResult {
	const mtu = parseMTU(draft.mtu);
	if (mtu === null) return { ok: false, errors: { tunMTU: 'tunMTUInvalid' } };
	const changed = tunChanged(draft, defaults);
	const normal = tunNormal(draft, defaults);
	const tun: TUN = {};
	if (changed.name && normal.name) tun.name = normal.name;
	if (changed.addresses && normal.addresses.length) tun.addresses = normal.addresses;
	if (changed.mtu && mtu) tun.mtu = mtu;
	if (changed.routes && normal.routes.length) tun.routes = normal.routes;
	if (changed.exclude && normal.exclude.length) tun.exclude = normal.exclude;
	if (changed.include && normal.include.length) tun.include = normal.include;
	if (normal.strictRoutes) tun.strict_routes = true;
	return { ok: true, tun };
}

export function readTPROXY(draft: TPROXYDraft, defaults: TPROXY = {}): TPROXYReadResult {
	const sets = parseSets(draft.sets);
	if (sets === null) return { ok: false, errors: { tproxySets: 'tproxySetsInvalid' } };
	const changed = tproxyChanged(draft, defaults);
	const normal = tproxyNormal(draft, defaults);
	const tproxy: TPROXY = {};
	if (changed.backend && draft.backend) tproxy.backend = draft.backend;
	if (changed.rules && normal.rules.length) tproxy.rules = normal.rules;
	if (Object.keys(sets).length) tproxy.sets = sets;
	return { ok: true, tproxy };
}

export const tunSnapshot = (draft: TUNDraft, defaults: TUN = {}): string =>
	JSON.stringify(tunNormal(draft, defaults));

export const tproxySnapshot = (draft: TPROXYDraft, defaults: TPROXY = {}): string =>
	JSON.stringify(tproxyNormal(draft, defaults));
