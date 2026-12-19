import type { MessageKey } from './i18n.svelte';
import { list } from './list';
import {
	MATCH_OPS,
	type Forward,
	type Match,
	type Route,
	type RouteKind,
	type Routing,
	type WayHop
} from './types';
import { normalizeWay } from './way';
import { hopsFrom, newHop, readWay, type HopDraft, type WayErrors } from './wayDraft';

// The routes that fork the forward way of a proxy rule, as the rule editor edits them: after the
// hops of a way they are tried in order for each connection, and the first whose conditions all
// match decides how it goes on, through a way of its own, which routes may fork again.

// One kind of condition and its values as typed, separated by commas or spaces. The kinds whose
// values are chosen, not typed, keep them the same way.
// A condition is negated by not. One that is a group holds conditions of its own instead of a
// kind and values, to any depth.
export interface ConditionDraft {
	id: number;
	kind: string;
	value: string;
	// The connection must not match it.
	not: boolean;
	// The conditions it puts together, instead of a kind and its values.
	group: GroupDraft | null;
}

// Conditions put together: a connection has to match every one of them, or with any, one at least.
export interface GroupDraft {
	any: boolean;
	conditions: ConditionDraft[];
}

export interface RouteDraft {
	// Rows are keyed by id, never by their content: editing a route must not remount it.
	id: number;
	// Whether one of the conditions is enough, instead of all of them.
	any: boolean;
	conditions: ConditionDraft[];
	// How the connections go on: HERE, WAY, actionTarget(action) or ruleTarget(name).
	target: string;
	// The hops they go on through with WAY, and the routes that fork the way after them. Another
	// target keeps their draft and saves none.
	way: HopDraft[];
	routes: RouteDraft[];
}

// Out where the fork is, through the hops before it.
export const HERE = 'here';
// On through the hops of the route, which may fork again.
export const WAY = 'way';

const ACTION = 'action:';

export const actionTarget = (action: string): string => ACTION + action;

const RULE = 'rule:';

// On as the proxy rule called name forwards its own connections: through its way and its routes,
// from this machine whatever hops come before the fork.
export const ruleTarget = (name: string): string => RULE + name;

// The rule a target hands the connections to, null for a target of another kind.
export const ruleOf = (target: string): string | null =>
	target.startsWith(RULE) ? target.slice(RULE.length) : null;

// A route's target as the server wrote it.
const targetOf = (route: Route, way: unknown[], after: unknown[]): string =>
	route.rule
		? ruleTarget(route.rule)
		: route.action
			? actionTarget(route.action)
			: way.length || after.length
				? WAY
				: HERE;

// What the routes can be made of when the server did not say: the kinds, actions and values this
// interface was written for. The server's answer replaces it, with whatever it has since learnt.
export const DEFAULT_ROUTING: Routing = {
	kinds: [
		{ name: 'asn' },
		{ name: 'domain', sniffs: true },
		{ name: 'geoip' },
		{ name: 'ip' },
		{ name: 'list', sniffs: true },
		{ name: 'network', values: ['tcp', 'udp'] },
		{ name: 'port' },
		{ name: 'process' },
		{
			name: 'protocol',
			values: ['tls', 'http', 'http2', 'ssh', 'socks4', 'socks5', 'quic', 'unknown'],
			sniffs: true
		},
		{ name: 'source' }
	],
	actions: ['direct', 'reject'],
	formats: [{ name: 'text' }],
	default_format: 'text',
	default_update_interval: '24h0m0s',
	min_update_interval: '1h0m0s'
};

// The kinds in the order they are offered: what a route is most often written for first, then
// whatever else the server has, by name.
const KIND_ORDER = [
	'domain',
	'list',
	'geoip',
	'ip',
	'asn',
	'protocol',
	'network',
	'port',
	'source',
	'process'
];

const rank = (name: string): number => {
	const index = KIND_ORDER.indexOf(name);
	return index < 0 ? KIND_ORDER.length : index;
};

export function routeKinds(routing: Routing | null): RouteKind[] {
	const kinds = list(routing?.kinds);
	return [...(kinds.length ? kinds : list(DEFAULT_ROUTING.kinds))].sort(
		(a, b) => rank(a.name) - rank(b.name) || a.name.localeCompare(b.name)
	);
}

export const routeActions = (routing: Routing | null): string[] => {
	const actions = list(routing?.actions);
	return actions.length ? actions : list(DEFAULT_ROUTING.actions);
};

// The kind that matches by the lists of the config.
export const LIST_KIND = 'list';

// The values a kind is chosen from, or null for a kind whose values are typed: those the server
// lists for it, and the lists of the config for the kind that matches by them.
export function choicesOf(
	kind: RouteKind | undefined,
	name: string,
	lists: readonly string[]
): string[] | null {
	if (name === LIST_KIND) return [...lists];
	const values = list(kind?.values);
	return values.length ? values : null;
}

// Values typed in one field: separated by commas or blanks, which none of them holds.
export const splitRouteValues = (value: string): string[] => value.split(/[\s,]+/).filter(Boolean);

// More choices than these are searched, not laid out side by side.
export const PICKER_FROM = 12;

// A chosen value is the same in any case: "CN" written in the YAML is the country offered as "cn".
const same = (left: string, right: string): boolean => left.toLowerCase() === right.toLowerCase();

export const hasValue = (condition: ConditionDraft, value: string): boolean =>
	splitRouteValues(condition.value).some((held) => same(held, value));

// The values a condition holds, each as the choice it is; one that is no choice stays as written.
export const chosenValues = (condition: ConditionDraft, choices: readonly string[]): string[] => [
	...new Set(
		splitRouteValues(condition.value).map(
			(held) => choices.find((choice) => same(choice, held)) ?? held
		)
	)
];

// Adds a chosen value to a condition, or takes it out; the others keep their order.
export function toggleValue(condition: ConditionDraft, value: string) {
	const values = splitRouteValues(condition.value);
	const index = values.findIndex((held) => same(held, value));
	if (index < 0) values.push(value);
	else values.splice(index, 1);
	condition.value = values.join(', ');
}

let sequence = 0;

export const newCondition = (kind: string, value = ''): ConditionDraft => ({
	id: ++sequence,
	kind,
	value,
	not: false,
	group: null
});

// A condition that puts conditions of its own together.
export const newGroup = (group: GroupDraft): ConditionDraft => ({
	id: ++sequence,
	kind: '',
	value: '',
	not: false,
	group
});

// The first kind the conditions put together there do not match by yet; a kind names its values
// once among them.
export const unusedKind = (group: GroupDraft, kinds: readonly RouteKind[]): string | null =>
	kinds.find(
		(kind) =>
			!group.conditions.some((condition) => !condition.group && condition.kind === kind.name)
	)?.name ?? null;

// Calls visit with every condition of a group, those of its groups after them, as they read.
export function eachCondition(group: GroupDraft, visit: (condition: ConditionDraft) => void) {
	for (const condition of group.conditions) {
		visit(condition);
		if (condition.group) eachCondition(condition.group, visit);
	}
}

// A route as it is most often written: the lists the rule selects once the configuration has some,
// and some domains until then, going on through a hop of its own, which is there to fill in: what
// a route can go on through, and fork after, is in sight from the start.
export function newRoute(kinds: readonly RouteKind[], lists: readonly string[] = []): RouteDraft {
	const first =
		lists.length && kinds.some((kind) => kind.name === LIST_KIND) ? LIST_KIND : kinds[0]?.name;
	return {
		id: ++sequence,
		any: false,
		conditions: first === undefined ? [] : [newCondition(first)],
		target: WAY,
		way: [newHop()],
		routes: []
	};
}

// The route of a fork that says how the connections no other matches go on: its last, when it has
// no conditions. A fork without one lets them leave where it is.
export const restOf = (routes: readonly RouteDraft[]): RouteDraft | null => {
	const last = routes[routes.length - 1];
	return last && !last.conditions.length ? last : null;
};

// Such a route, going on as target says: through a hop to fill in, with WAY.
export const newRest = (target: string): RouteDraft => ({
	id: ++sequence,
	any: false,
	conditions: [],
	target,
	way: target === WAY ? [newHop()] : [],
	routes: []
});

// What is left of a fork once a route is taken out of it, when all that is left is the route for
// the connections no other matches: with no other there is nothing to tell them from, so the way
// does not fork there. Where they went on through hops, those hops, and the routes after them,
// are the way's own again, after the hops it had: forking a way and taking the new route out
// leaves it as it was. Where they left there, the fork is gone. Where they are refused or leave
// this machine directly, that still has to be said, and the fork stays. Returns whether the fork
// is gone.
export function settleFork(way: HopDraft[], routes: RouteDraft[]): boolean {
	const rest = routes.length === 1 ? restOf(routes) : null;
	if (!rest) return false;
	if (rest.target === WAY) {
		way.unshift(...rest.way);
		routes.splice(0, 1, ...rest.routes);
		return true;
	}
	if (rest.target !== HERE) return false;
	routes.splice(0);
	return true;
}

// Forks a way where one of its hops begins, as connections pass it. A way is written from its far
// end, so the hops up to index are those from there on: they leave the way, and go on, with the
// routes that forked it after them, as the way of the route for the connections no other matches.
// A new route comes before it, to say which connections go another way from there; it is returned.
export function splitWay(
	way: HopDraft[],
	routes: RouteDraft[],
	index: number,
	kinds: readonly RouteKind[],
	lists: readonly string[] = []
): RouteDraft {
	const rest: RouteDraft = {
		id: ++sequence,
		any: false,
		conditions: [],
		target: WAY,
		way: way.splice(0, index + 1),
		routes: routes.splice(0)
	};
	const route = newRoute(kinds, lists);
	routes.push(route, rest);
	return route;
}

// One way of the tree a forward way is: its hops, and the routes that fork it after them. The way
// of the rule itself has no owner; every route that goes on through hops owns one.
export interface Leg {
	owner: RouteDraft | null;
	// The number of the owner among the routes of the rule, "2" or "2.1"; '' for the way of the rule.
	number: string;
	hops: HopDraft[];
	routes: RouteDraft[];
	// Whether hops come before it: this machine dials none of the hops of a way that comes after some.
	preceded: boolean; // The listen way: this machine dials it to open the port, and no connection leaves by it.
	inward?: boolean;
}

// The number of a route of a leg, by its place among them.
export const routeNumber = (leg: Leg, index: number): string =>
	(leg.number && leg.number + '.') + (index + 1);

// The leg a route of another goes on through.
export const legOf = (leg: Leg, index: number): Leg => {
	const route = leg.routes[index];
	return {
		owner: route,
		number: routeNumber(leg, index),
		hops: route.way,
		routes: route.routes,
		preceded: leg.preceded || leg.hops.length > 0
	};
};

// Every leg of a forward way, that of the rule first and those of the routes that go on through
// hops as they come. What a route that does not go on keeps of a way is no leg: it shows nowhere.
export function legsOf(hops: HopDraft[], routes: RouteDraft[]): Leg[] {
	const legs: Leg[] = [];
	const walk = (leg: Leg) => {
		legs.push(leg);
		leg.routes.forEach((route, index) => {
			if (route.target === WAY) walk(legOf(leg, index));
		});
	};
	walk({ owner: null, number: '', hops, routes, preceded: false });
	return legs;
}

// What of the tree is being edited: a hop of a leg, a route, or the branch of the connections no
// route of a fork matches, named by the route whose way forks there, null for that of the rule.
export type Picked =
	| { kind: 'hop'; id: number }
	| { kind: 'route'; id: number }
	| { kind: 'rest'; owner: number | null };

// Where what is picked is in the tree.
export type Found =
	| { kind: 'hop'; leg: Leg; index: number; hop: HopDraft }
	| { kind: 'route'; leg: Leg; index: number; route: RouteDraft; number: string }
	// The rest is a route once it does not just leave where the fork is; until then it has no number.
	| { kind: 'rest'; leg: Leg; route: RouteDraft | null; number: string };

const restFound = (leg: Leg): Found => {
	const route = restOf(leg.routes);
	return {
		kind: 'rest',
		leg,
		route,
		number: route ? routeNumber(leg, leg.routes.length - 1) : ''
	};
};

// Finds what is picked among the legs; null when it is not there any more. The route for the
// connections no other matches is found as the rest of its fork.
export function findPicked(legs: readonly Leg[], picked: Picked | null): Found | null {
	if (!picked) return null;
	for (const leg of legs) {
		if (picked.kind === 'hop') {
			const index = leg.hops.findIndex((hop) => hop.id === picked.id);
			if (index >= 0) return { kind: 'hop', leg, index, hop: leg.hops[index] };
		} else if (picked.kind === 'route') {
			const index = leg.routes.findIndex((route) => route.id === picked.id);
			if (index < 0) continue;
			const route = leg.routes[index];
			if (restOf(leg.routes) === route) return restFound(leg);
			return { kind: 'route', leg, index, route, number: routeNumber(leg, index) };
		} else if ((leg.owner?.id ?? null) === picked.owner) {
			return leg.routes.length ? restFound(leg) : null;
		}
	}
	return null;
}

// What picks something found again.
export const pickedOf = (found: Found): Picked =>
	found.kind === 'hop'
		? { kind: 'hop', id: found.hop.id }
		: found.kind === 'route'
			? { kind: 'route', id: found.route.id }
			: { kind: 'rest', owner: found.leg.owner?.id ?? null };

// Adds a hop to a way after `gap` of its hops, counted as connections pass them: a way is written
// from its far end, so after all of them is its start.
export function addHopAt(hops: HopDraft[], gap: number): HopDraft {
	const hop = newHop();
	hops.splice(hops.length - gap, 0, hop);
	return hop;
}

// Forks a leg after `gap` of its hops, counted as connections pass them, and returns the new route
// there is to fill in. After the last hop that is a route of its own fork, before the one for the
// rest; before it, the hops from there on go on after the new fork, as splitWay moves them.
export function forkAt(
	leg: Leg,
	gap: number,
	kinds: readonly RouteKind[],
	lists: readonly string[] = []
): RouteDraft {
	if (gap < leg.hops.length)
		return splitWay(leg.hops, leg.routes, leg.hops.length - gap - 1, kinds, lists);
	const route = newRoute(kinds, lists);
	leg.routes.splice(leg.routes.length - (restOf(leg.routes) ? 1 : 0), 0, route);
	return route;
}

export const hopInvalid = (hop: HopDraft, errors: RouteErrors): boolean =>
	hop.urls.some((url) => errors.urls?.[url.id] !== undefined);

export function routeInvalid(route: RouteDraft, errors: RouteErrors): boolean {
	let invalid = false;
	eachCondition(route, (condition) => {
		invalid ||= errors.routeValues?.[condition.id] !== undefined;
	});
	return invalid;
}

// The first of the tree that errors marks, as the tree reads: the hops of a way as connections pass
// them, then each route of its fork with its own way after it. Null when nothing is marked.
export function firstInvalid(
	hops: readonly HopDraft[],
	routes: readonly RouteDraft[],
	errors: RouteErrors
): Picked | null {
	const hop = [...hops].reverse().find((entry) => hopInvalid(entry, errors));
	if (hop) return { kind: 'hop', id: hop.id };
	for (const route of routes) {
		if (routeInvalid(route, errors)) return { kind: 'route', id: route.id };
		if (route.target !== WAY) continue;
		const within = firstInvalid(route.way, route.routes, errors);
		if (within) return within;
	}
	return null;
}

const valuesText = (values: unknown): string =>
	Array.isArray(values) ? values.join(', ') : String(values ?? '');

const matchesOf = (matches: Match | Match[] | undefined): Match[] =>
	Array.isArray(matches) ? matches : matches ? [matches] : [];

const isOp = (name: string): boolean => (MATCH_OPS as readonly string[]).includes(name);

// The conditions of a match as they are edited: its kinds, then what it must not match, what it
// must as well, and the matches one of which will do, as a group. A match that is only such
// matches is the group of them.
export function groupFrom(match: Match | null | undefined): GroupDraft {
	const conditions = Object.entries(match ?? {})
		.filter(([kind]) => !isOp(kind))
		.sort(([a], [b]) => rank(a) - rank(b) || a.localeCompare(b))
		.map(([kind, values]) => newCondition(kind, valuesText(values)));
	for (const sub of matchesOf(match?.not)) conditions.push(negated(conditionFrom(sub)));
	for (const sub of matchesOf(match?.and)) conditions.push(conditionFrom(sub));
	const either = matchesOf(match?.or);
	if (either.length) {
		const group = { any: true, conditions: either.map(conditionFrom) };
		if (!conditions.length) return group;
		conditions.push(newGroup(group));
	}
	return { any: false, conditions };
}

// A match as one condition: the one it is made of, or the group of those it is.
function conditionFrom(match: Match): ConditionDraft {
	const group = groupFrom(match);
	return group.conditions.length === 1 ? group.conditions[0] : newGroup(group);
}

function negated(condition: ConditionDraft): ConditionDraft {
	if (condition.not) return { ...newGroup({ any: false, conditions: [condition] }), not: true };
	condition.not = true;
	return condition;
}

export const routesDraftFrom = (routes: Route[] | null | undefined): RouteDraft[] =>
	list(routes).map((route) => {
		const way = hopsFrom(route.way);
		const after = routesDraftFrom(route.routes);
		return {
			id: ++sequence,
			...groupFrom(route.match),
			target: targetOf(route, way, after),
			way,
			routes: after
		};
	});

export interface RouteErrors extends WayErrors {
	// Of the conditions, keyed by ConditionDraft.id.
	routeValues?: Record<number, MessageKey>;
}

// The routes as the server takes them, those after their ways too, with what does not read marked
// in errors. A kind a route names twice has the values of both. A last route that says nothing, no
// conditions and no way on but out where the fork is, is what a fork does without it: it is left
// out.
export function readRoutes(drafts: readonly RouteDraft[], errors: RouteErrors): Route[] {
	const routes = readEach(drafts, errors);
	const last = routes[routes.length - 1];
	if (last && !Object.keys(last).length) routes.pop();
	return routes;
}

function readEach(drafts: readonly RouteDraft[], errors: RouteErrors): Route[] {
	return drafts.map((draft) => {
		const route: Route = {};
		if (draft.conditions.length) route.match = readGroup(draft, errors);
		if (draft.target === WAY) {
			const way = readWay(draft.way, errors);
			if (way.length) route.way = way;
			const after = readRoutes(draft.routes, errors);
			if (after.length) route.routes = after;
		} else if (ruleOf(draft.target) !== null) {
			route.rule = ruleOf(draft.target)!;
		} else if (draft.target !== HERE) {
			route.action = draft.target.slice(ACTION.length);
		}
		return route;
	});
}

// A condition as a match, without its negation: its kind with its values, or what its group reads as.
function readCondition(condition: ConditionDraft, errors: RouteErrors): Match {
	if (condition.group) {
		if (!condition.group.conditions.length)
			(errors.routeValues ??= {})[condition.id] = 'routeValueRequired';
		return readGroup(condition.group, errors);
	}
	const values = splitRouteValues(condition.value);
	if (!values.length) (errors.routeValues ??= {})[condition.id] = 'routeValueRequired';
	return { [condition.kind]: [...new Set(values)] };
}

// Conditions as the match the server takes. All of them: the kinds beside each other, a kind named
// twice with the values of both, the negated under not, a group of which any will do as or, and
// any other group under and. Any of them: each a match under or.
function readGroup(group: GroupDraft, errors: RouteErrors): Match {
	if (group.any) {
		const either = group.conditions.map((condition): Match => {
			const match = readCondition(condition, errors);
			return condition.not ? { not: [match] } : match;
		});
		return either.length === 1 ? either[0] : { or: either };
	}
	const match: Match = {};
	const not: Match[] = [];
	const and: Match[] = [];
	let or: Match[] | null = null;
	for (const condition of group.conditions) {
		const read = readCondition(condition, errors);
		if (condition.not) not.push(read);
		else if (!condition.group) {
			const held = ((match[condition.kind] as string[] | undefined) ??= []);
			for (const value of read[condition.kind] as string[])
				if (!held.includes(value)) held.push(value);
		} else if (Array.isArray(read.or) && Object.keys(read).length === 1 && !or) or = read.or;
		else and.push(read);
	}
	if (not.length) match.not = not;
	if (and.length) match.and = and;
	if (or) match.or = or;
	return match;
}

// What conditions read as, piece by piece: a kind with its values, or a word that puts them
// together. Those all of which a route asks for follow each other without a word.
export type ConditionPiece =
	{ kind: string; values: string[] } | { op: 'not' | 'and' | 'or' | 'open' | 'close' };

export function conditionPieces(group: GroupDraft, top = true): ConditionPiece[] {
	const pieces: ConditionPiece[] = [];
	group.conditions.forEach((condition, index) => {
		if (index && (group.any || !top)) pieces.push({ op: group.any ? 'or' : 'and' });
		if (condition.not) pieces.push({ op: 'not' });
		if (!condition.group)
			pieces.push({ kind: condition.kind, values: splitRouteValues(condition.value) });
		else if (condition.group.conditions.length === 1 && !condition.group.conditions[0].group)
			pieces.push(...conditionPieces(condition.group, false));
		else pieces.push({ op: 'open' }, ...conditionPieces(condition.group, false), { op: 'close' });
	});
	return pieces;
}

// Calls visit with every match of a match, those it puts together after it.
export function eachMatch(match: Match | null | undefined, visit: (match: Match) => void) {
	if (!match) return;
	visit(match);
	for (const op of MATCH_OPS) for (const sub of matchesOf(match[op])) eachMatch(sub, visit);
}

// Calls visit with every route of routes, and of the routes after their ways, in their order.
export function eachRoute(routes: Route[] | null | undefined, visit: (route: Route) => void) {
	for (const route of list(routes)) {
		visit(route);
		eachRoute(route.routes, visit);
	}
}

// A route as it is read, not edited: on the overview, under the exit chain it forks.
export interface RouteOutline {
	// Its number among the routes of the rule: "2", and "2.1" for the first after the way of the second.
	number: string;
	// What it matches, as it reads; nothing for the route of the connections no other matches.
	conditions: ConditionPiece[];
	// HERE, WAY, actionTarget(action) or ruleTarget(name), as RouteDraft.target.
	target: string;
	// The hops it goes on through, hop 1 the nearest the destination, and the routes after them.
	way: WayHop[];
	routes: RouteOutline[];
}

export const outlineRoutes = (routes: Route[] | null | undefined, prefix = ''): RouteOutline[] =>
	list(routes).map((route, index) => {
		const number = prefix + (index + 1);
		const way = normalizeWay(route.way);
		const after = outlineRoutes(route.routes, number + '.');
		return {
			number,
			conditions: conditionPieces(groupFrom(route.match)),
			target: targetOf(route, way, after),
			way,
			routes: after
		};
	});

// The routes of a draft as they read, whatever of them does not save yet: a hop with nothing
// written is none.
export const outlineDrafts = (drafts: readonly RouteDraft[]): RouteOutline[] =>
	outlineRoutes(readRoutes(drafts, {}));

// Where the hops of the ways of the routes are in the numbering of the server, which counts them
// after those of the way they fork: each way in turn, then the ways of the routes after it.
export interface BranchHop {
	// The index of the hop among the forward hops of the rule.
	index: number;
	// The number of the route whose way it is of, as RouteOutline.number.
	route: string;
}

export function branchHops(forward: Forward | null | undefined): BranchHop[] {
	const hops: BranchHop[] = [];
	let index = normalizeWay(forward?.way).length;
	const walk = (routes: RouteOutline[]) => {
		for (const route of routes) {
			for (let hop = 0; hop < route.way.length; hop++)
				hops.push({ index: index++, route: route.number });
			walk(route.routes);
		}
	};
	walk(outlineRoutes(forward?.routes));
	return hops;
}
