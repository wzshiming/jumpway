import { parseSets } from './captureSettings';
import type { MessageKey } from './i18n/en';
import { readLines } from './settings';
import { list, type Nullable, type Outbound, type Route, type WayHop } from './types';
import { normalizeWay, serializeWay } from './way';

// The routes as the Settings page edits them. Rules and sets are edited one per line, as those of
// TPROXY; an outbound's way one hop per line, the URLs of a load-balanced hop separated by |. The
// server checks the rules, the outbound names and the URLs.

// The outbounds every route may name without defining them.
export const BUILTIN_OUTBOUNDS = ['proxy', 'direct', 'reject'] as const;

// Rows are keyed by id, never by their name: renaming an outbound must not remount its inputs.
export interface OutboundDraft {
	id: number;
	name: string;
	// rule sends the traffic through the forward way of a proxy rule; way through a way of its own.
	kind: 'rule' | 'way';
	rule: string;
	way: string;
}

export interface RouteDraft {
	// One route per line, in the order they apply.
	rules: string;
	// One set per line: its name, =, then its IPs and CIDRs separated by commas or spaces.
	sets: string;
	outbounds: OutboundDraft[];
	// A destination named by its domain is resolved for the routes that match addresses.
	resolveDomains: boolean;
}

export interface OutboundErrors {
	name?: MessageKey;
	target?: MessageKey;
}

export interface RouteErrors {
	routeSets?: MessageKey;
	// By OutboundDraft.id.
	outbounds?: Record<number, OutboundErrors>;
}

export type RouteReadResult = { ok: true; route: Route } | { ok: false; errors: RouteErrors };

let sequence = 0;

export const newOutbound = (
	name = '',
	kind: OutboundDraft['kind'] = 'rule',
	rule = '',
	way = ''
): OutboundDraft => ({ id: ++sequence, name, kind, rule, way });

// One hop per line, its URLs joined by |.
export const wayText = (way: Outbound['way']): string =>
	normalizeWay(way)
		.map((hop) => hop.lb.join('|'))
		.join('\n');

export const readWayText = (value: string): WayHop[] =>
	serializeWay(readLines(value).map((line) => ({ lb: line.split('|') })));

const setLines = (sets: Nullable<Record<string, Nullable<string[]>>>) =>
	Object.keys(sets ?? {})
		.sort()
		.map((name) => `${name} = ${list(sets?.[name]).join(', ')}`)
		.join('\n');

export const routeDraftFrom = (route: Route | null | undefined): RouteDraft => ({
	rules: list(route?.rules).join('\n'),
	sets: setLines(route?.sets),
	outbounds: Object.keys(route?.outbounds ?? {})
		.sort()
		.map((name) => {
			const outbound = route?.outbounds?.[name] ?? {};
			return outbound.rule
				? newOutbound(name, 'rule', outbound.rule)
				: newOutbound(name, 'way', '', wayText(outbound.way));
		}),
	resolveDomains: route?.resolve_domains !== false
});

// Whitespace, blank lines and the order of the sets and outbounds change nothing.
const routeNormal = (draft: RouteDraft) => {
	const sets = parseSets(draft.sets);
	return {
		rules: readLines(draft.rules),
		sets: sets
			? Object.keys(sets)
					.sort()
					.map((name) => [name, sets[name]])
			: readLines(draft.sets),
		outbounds: draft.outbounds
			.map((row) => ({
				name: row.name.trim(),
				kind: row.kind,
				target: row.kind === 'rule' ? row.rule : readWayText(row.way)
			}))
			.sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0)),
		resolveDomains: draft.resolveDomains
	};
};

export const routeSnapshot = (draft: RouteDraft): string => JSON.stringify(routeNormal(draft));

// The draft as the server takes it, or the errors of the fields that do not read.
export function readRoute(draft: RouteDraft): RouteReadResult {
	const errors: RouteErrors = {};
	const sets = parseSets(draft.sets);
	if (sets === null) errors.routeSets = 'tproxySetsInvalid';
	const outbounds: Record<string, Outbound> = {};
	for (const row of draft.outbounds) {
		const own: OutboundErrors = {};
		const name = row.name.trim();
		if (!name) own.name = 'outboundNameRequired';
		else if ((BUILTIN_OUTBOUNDS as readonly string[]).includes(name))
			own.name = 'outboundNameBuiltin';
		else if (Object.hasOwn(outbounds, name)) own.name = 'outboundNameTaken';
		const outbound: Outbound = {};
		if (row.kind === 'rule') {
			if (row.rule) outbound.rule = row.rule;
			else own.target = 'outboundRuleRequired';
		} else {
			const way = readWayText(row.way);
			if (way.length) outbound.way = way;
			else own.target = 'outboundWayRequired';
		}
		if (own.name || own.target) (errors.outbounds ??= {})[row.id] = own;
		else outbounds[name] = outbound;
	}
	if (errors.routeSets || errors.outbounds) return { ok: false, errors };
	const route: Route = {};
	const rules = readLines(draft.rules);
	if (rules.length) route.rules = rules;
	if (sets && Object.keys(sets).length) route.sets = sets;
	if (Object.keys(outbounds).length) route.outbounds = outbounds;
	if (!draft.resolveDomains) route.resolve_domains = false;
	return { ok: true, route };
}
