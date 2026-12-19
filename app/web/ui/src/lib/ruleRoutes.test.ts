import { describe, expect, test } from 'vitest';
import { routedRulesFixture, routingFixture } from '../../e2e/fixtures/api';
import {
	actionTarget,
	addHopAt,
	branchHops,
	choicesOf,
	chosenValues,
	conditionPieces,
	DEFAULT_ROUTING,
	eachRoute,
	findPicked,
	firstInvalid,
	forkAt,
	groupFrom,
	hasValue,
	HERE,
	hopInvalid,
	legOf,
	legsOf,
	newCondition,
	newGroup,
	newRest,
	newRoute,
	outlineDrafts,
	outlineRoutes,
	pickedOf,
	PICKER_FROM,
	readRoutes,
	ruleOf,
	ruleTarget,
	restOf,
	routeActions,
	routeInvalid,
	routeKinds,
	routeNumber,
	routesDraftFrom,
	settleFork,
	splitRouteValues,
	splitWay,
	toggleValue,
	unusedKind,
	WAY,
	type RouteDraft,
	type RouteErrors
} from './ruleRoutes';
import type { Match, Route } from './types';
import { hopsFrom, newHop, readWay, type HopDraft } from './wayDraft';

interface Shape {
	when: string[][];
	then: string;
	way?: string[][];
	routes?: Shape[];
}

const shape = (drafts: RouteDraft[]): Shape[] =>
	drafts.map((draft) => ({
		when: draft.conditions.map((condition) => [condition.kind, condition.value]),
		then: draft.target,
		...(draft.way.length ? { way: draft.way.map((hop) => hop.urls.map((url) => url.value)) } : {}),
		...(draft.routes.length ? { routes: shape(draft.routes) } : {})
	}));

const draft = (target: string, conditions = [newCondition('port', '443')]): RouteDraft => ({
	id: 0,
	any: false,
	conditions,
	target,
	way: [],
	routes: []
});

// A way that forks twice: what the third route matches goes on through tokyo, and from there what
// its own route matches through two more hops; the fourth leaves where the fork is.
const tree: Route[] = [
	{ match: { port: ['443', '8000-8999'], domain: ['ads.example'] }, action: 'reject' },
	{ match: { geoip: ['cn', 'private'] }, action: 'direct' },
	{
		match: { network: 'tcp', list: ['gfw'] },
		way: ['http://tokyo.example:8080'],
		routes: [
			{
				match: { port: '22' },
				way: [
					{ lb: ['ssh://osaka.example:22'] },
					'socks5://kobe-a.example:1080|socks5://kobe-b.example:1080'
				]
			},
			{ match: { protocol: ['quic'] }, action: 'reject' }
		]
	},
	{}
];

describe('the routes that fork a way', () => {
	test('a route that hands its connections to a rule reads back, and outlines, as one', () => {
		const stored = [
			{ match: { domain: ['office.example'] }, rule: 'office' },
			{ way: [{ lb: ['http://jp.example:1'] }], routes: [{ rule: 'office' }] }
		];
		const drafts = routesDraftFrom(stored);
		expect(drafts[0].target).toBe(ruleTarget('office'));
		expect(ruleOf(drafts[0].target)).toBe('office');
		expect(ruleOf(actionTarget('direct'))).toBeNull();
		expect(drafts[1].routes[0].target).toBe('rule:office');
		expect(readRoutes(drafts, {})).toEqual(stored);
		expect(outlineRoutes(stored).map((route) => route.target)).toEqual(['rule:office', WAY]);
	});

	test('stored routes become rows in the order kinds are offered, the routes after their ways under them, and read back', () => {
		const drafts = routesDraftFrom(tree);
		expect(shape(drafts)).toEqual([
			{
				when: [
					['domain', 'ads.example'],
					['port', '443, 8000-8999']
				],
				then: 'action:reject'
			},
			{ when: [['geoip', 'cn, private']], then: 'action:direct' },
			{
				when: [
					['list', 'gfw'],
					['network', 'tcp']
				],
				then: WAY,
				way: [['http://tokyo.example:8080']],
				routes: [
					{
						when: [['port', '22']],
						then: WAY,
						way: [
							['ssh://osaka.example:22'],
							['socks5://kobe-a.example:1080', 'socks5://kobe-b.example:1080']
						]
					},
					{ when: [['protocol', 'quic']], then: 'action:reject' }
				]
			},
			{ when: [], then: HERE }
		]);
		const errors: RouteErrors = {};
		expect(readRoutes(drafts, errors)).toEqual([
			{ match: { domain: ['ads.example'], port: ['443', '8000-8999'] }, action: 'reject' },
			{ match: { geoip: ['cn', 'private'] }, action: 'direct' },
			{
				match: { list: ['gfw'], network: ['tcp'] },
				way: [{ lb: ['http://tokyo.example:8080'] }],
				routes: [
					{
						match: { port: ['22'] },
						way: [
							{ lb: ['ssh://osaka.example:22'] },
							{ lb: ['socks5://kobe-a.example:1080', 'socks5://kobe-b.example:1080'] }
						]
					},
					{ match: { protocol: ['quic'] }, action: 'reject' }
				]
			}
			// The last route of what was stored says nothing, no conditions and no way on but out
			// where the fork is: that is what the fork does without it, so it is not written again.
		]);
		expect(errors).toEqual({});
		expect(routesDraftFrom(null)).toEqual([]);
		expect(routesDraftFrom(undefined)).toEqual([]);
		// Rows are told apart by ids of their own, at every depth: the routes and their conditions,
		// and the hops and their URLs.
		const rowIds = (rows: RouteDraft[]): number[] =>
			rows.flatMap((row) => [
				row.id,
				...row.conditions.map((condition) => condition.id),
				...rowIds(row.routes)
			]);
		const hopIds = (rows: RouteDraft[]): number[] =>
			rows.flatMap((row) => [
				...row.way.flatMap((hop) => [hop.id, ...hop.urls.map((url) => url.id)]),
				...hopIds(row.routes)
			]);
		expect(new Set(rowIds(drafts)).size).toBe(rowIds(drafts).length);
		expect(rowIds(drafts)).toHaveLength(13);
		expect(new Set(hopIds(drafts)).size).toBe(hopIds(drafts).length);
		expect(hopIds(drafts)).toHaveLength(7);
	});

	test('a route that forks again without hops of its own still goes on, and one that only matches leaves where the fork is', () => {
		const drafts = routesDraftFrom([
			{ match: { network: 'udp' }, routes: [{ match: { port: '53' }, action: 'direct' }] },
			{ match: { port: '80' } }
		]);
		expect(shape(drafts)).toEqual([
			{
				when: [['network', 'udp']],
				then: WAY,
				routes: [{ when: [['port', '53']], then: 'action:direct' }]
			},
			{ when: [['port', '80']], then: HERE }
		]);
		expect(readRoutes(drafts, {})).toEqual([
			{
				match: { network: ['udp'] },
				routes: [{ match: { port: ['53'] }, action: 'direct' }]
			},
			{ match: { port: ['80'] } }
		]);
	});

	test('only a route that goes on saves hops and routes: another target keeps their draft and saves none', () => {
		const [route] = routesDraftFrom([tree[2]]);
		route.target = actionTarget('direct');
		expect(readRoutes([route], {})).toEqual([
			{ match: { list: ['gfw'], network: ['tcp'] }, action: 'direct' }
		]);
		route.target = HERE;
		expect(readRoutes([route], {})).toEqual([{ match: { list: ['gfw'], network: ['tcp'] } }]);
		// Back on its way, they are what they were.
		route.target = WAY;
		expect(readRoutes([route], {})).toEqual([
			{
				match: { list: ['gfw'], network: ['tcp'] },
				way: [{ lb: ['http://tokyo.example:8080'] }],
				routes: readRoutes(routesDraftFrom(tree[2].routes), {})
			}
		]);
		// The outline of a draft reads the same way: the routes of a way that is not taken are none.
		const numbers = (routes: ReturnType<typeof outlineDrafts>): string[] =>
			routes.flatMap((entry) => [entry.number, ...numbers(entry.routes)]);
		expect(numbers(outlineDrafts([route]))).toEqual(['1', '1.1', '1.2']);
		route.target = HERE;
		expect(numbers(outlineDrafts([route]))).toEqual(['1']);
		expect(outlineDrafts([])).toEqual([]);
	});

	test('values are separated by commas or blanks, and a kind named twice has those of both', () => {
		expect(splitRouteValues(' example.com,*.example.org\n10.0.0.0/8  cn ,, ')).toEqual([
			'example.com',
			'*.example.org',
			'10.0.0.0/8',
			'cn'
		]);
		const route = draft(actionTarget('direct'), [
			newCondition('domain', 'a.example, b.example'),
			newCondition('domain', 'b.example c.example')
		]);
		expect(readRoutes([route], {})).toEqual([
			{ match: { domain: ['a.example', 'b.example', 'c.example'] }, action: 'direct' }
		]);
	});

	test('a condition without a value and a hop without a usable URL are marked on their rows, at any depth', () => {
		const empty = newCondition('domain', ' , ');
		const filled = newCondition('port', '443');
		const blank = newHop(['']);
		const bare = newHop(['127.0.0.1:8080']);
		const deep = newCondition('asn', '');
		const drafts: RouteDraft[] = [
			draft(actionTarget('direct'), [empty, filled]),
			{
				...draft(WAY),
				way: [blank, bare],
				routes: [draft(actionTarget('reject'), [deep])]
			},
			// What is not saved is not checked.
			{ ...draft(HERE), way: [newHop([''])], routes: [draft(HERE, [newCondition('ip', '')])] }
		];
		const errors: RouteErrors = {};
		readRoutes(drafts, errors);
		expect(errors).toEqual({
			routeValues: { [empty.id]: 'routeValueRequired', [deep.id]: 'routeValueRequired' },
			urls: { [blank.urls[0].id]: 'hopUrlEmpty', [bare.urls[0].id]: 'hopUrlNoScheme' }
		});
	});

	test('the kinds and actions are the server’s, and those the editor knows without it', () => {
		expect(routeKinds(routingFixture).map((kind) => kind.name)).toEqual([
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
		]);
		expect(routeKinds(null)).toEqual(routeKinds(DEFAULT_ROUTING));
		expect(routeKinds(null).map((kind) => kind.name)).toEqual(
			routeKinds(routingFixture).map((kind) => kind.name)
		);
		// A kind the server has learnt since comes after those the editor orders, by name.
		expect(
			routeKinds({
				...routingFixture,
				kinds: [{ name: 'user' }, { name: 'domain' }, { name: 'inbound' }]
			}).map((kind) => kind.name)
		).toEqual(['domain', 'inbound', 'user']);
		// Through the way and on through more hops are not actions: a route takes them by having none.
		expect(routeActions(routingFixture)).toEqual(['direct', 'reject']);
		expect(routeActions({ ...routingFixture, actions: null })).toEqual(['direct', 'reject']);
		expect(routeActions(null)).toEqual(['direct', 'reject']);
	});

	test('a kind of fixed values is chosen from them, and a list from the lists of the configuration', () => {
		const kinds = routeKinds(routingFixture);
		const kind = (name: string) => kinds.find((entry) => entry.name === name);
		expect(choicesOf(kind('network'), 'network', ['gfw'])).toEqual(['tcp', 'udp']);
		expect(choicesOf(kind('protocol'), 'protocol', [])).toContain('tls');
		expect(choicesOf(kind('list'), 'list', ['gfw', 'mine'])).toEqual(['gfw', 'mine']);
		expect(choicesOf(kind('list'), 'list', [])).toEqual([]);
		expect(choicesOf(kind('domain'), 'domain', ['gfw'])).toBeNull();
		expect(choicesOf(undefined, 'process', ['gfw'])).toBeNull();

		const condition = newCondition('network');
		toggleValue(condition, 'udp');
		toggleValue(condition, 'tcp');
		expect(condition.value).toBe('udp, tcp');
		expect(hasValue(condition, 'tcp')).toBe(true);
		toggleValue(condition, 'udp');
		expect(condition.value).toBe('tcp');
		expect(hasValue(condition, 'udp')).toBe(false);
	});

	test('countries are chosen too: every one of them is offered, more than fit side by side, and one is the same in any case', () => {
		const kinds = routeKinds(routingFixture);
		const countries = choicesOf(
			kinds.find((kind) => kind.name === 'geoip'),
			'geoip',
			[]
		)!;
		expect(countries).toHaveLength(250);
		expect(countries.slice(0, 3)).toEqual(['private', 'ad', 'ae']);
		expect(countries.length).toBeGreaterThan(PICKER_FROM);
		// As a configuration file may write them: in capitals, and with a code that is none.
		const condition = newCondition('geoip', 'CN, Private, zz');
		expect(chosenValues(condition, countries)).toEqual(['cn', 'private', 'zz']);
		expect(hasValue(condition, 'cn')).toBe(true);
		toggleValue(condition, 'cn');
		expect(condition.value).toBe('Private, zz');
		toggleValue(condition, 'jp');
		expect(chosenValues(condition, countries)).toEqual(['private', 'zz', 'jp']);
		// Twice the same country is one choice.
		expect(chosenValues(newCondition('geoip', 'us US'), countries)).toEqual(['us']);
	});

	test('a new route selects lists once there are some, domains until then, and goes on through a hop to fill in; a kind is offered once', () => {
		const kinds = routeKinds(routingFixture);
		expect(shape([newRoute(kinds, ['gfw'])])).toEqual([
			{ when: [['list', '']], then: WAY, way: [['']] }
		]);
		expect(
			shape([
				newRoute(
					kinds.filter((kind) => kind.name !== 'list'),
					['gfw']
				)
			])
		).toEqual([{ when: [['domain', '']], then: WAY, way: [['']] }]);
		const route = newRoute(kinds);
		expect(shape([route])).toEqual([{ when: [['domain', '']], then: WAY, way: [['']] }]);
		// The hop is there to fill in: left blank it does not save, and is marked.
		const errors: RouteErrors = {};
		expect(readRoutes([{ ...route, conditions: [newCondition('port', '22')] }], errors)).toEqual([
			{ match: { port: ['22'] } }
		]);
		expect(errors.urls).toEqual({ [route.way[0].urls[0].id]: 'hopUrlEmpty' });
		expect(unusedKind(route, kinds)).toBe('list');
		route.conditions = kinds.map((kind) => newCondition(kind.name));
		expect(unusedKind(route, kinds)).toBeNull();
		expect(newRoute([]).conditions).toEqual([]);
	});

	test('a way forks where one of its hops begins: the hops from there on go on as the way of a route for every connection, behind a new one', () => {
		const kinds = routeKinds(routingFixture);
		// Written from its far end: this machine dials c, then b, then a, the exit node.
		const way = [newHop(['socks5://a:1']), newHop(['socks5://b:1']), newHop(['socks5://c:1'])];
		const routes = [draft(actionTarget('reject'))];
		// Before b, as connections pass it: c stays, b and a go on after the fork.
		const added = splitWay(way, routes, 1, kinds, ['gfw']);
		expect(way.map((hop) => hop.urls[0].value)).toEqual(['socks5://c:1']);
		expect(routes[0]).toBe(added);
		expect(shape(routes)).toEqual([
			{ when: [['list', '']], then: WAY, way: [['']] },
			{
				when: [],
				then: WAY,
				way: [['socks5://a:1'], ['socks5://b:1']],
				routes: [{ when: [['port', '443']], then: 'action:reject' }]
			}
		]);
		expect(new Set([...routes, ...routes[1].routes].map((route) => route.id)).size).toBe(3);
		// Once the new route is filled in the rule reads as the tree it is: what does not match the
		// first route goes the way there was.
		added.conditions[0].value = 'gfw';
		added.way[0].urls[0].value = 'http://tokyo:8080';
		expect(readRoutes(routes, {})).toEqual([
			{ match: { list: ['gfw'] }, way: [{ lb: ['http://tokyo:8080'] }] },
			{
				way: [{ lb: ['socks5://a:1'] }, { lb: ['socks5://b:1'] }],
				routes: [{ match: { port: ['443'] }, action: 'reject' }]
			}
		]);
		// Before the hop this machine dials, the way forks at this machine: none of it is left.
		const whole = [newHop(['socks5://a:1']), newHop(['socks5://b:1'])];
		const forked: RouteDraft[] = [];
		splitWay(whole, forked, 1, kinds);
		expect(whole).toEqual([]);
		expect(shape(forked)).toEqual([
			{ when: [['domain', '']], then: WAY, way: [['']] },
			{ when: [], then: WAY, way: [['socks5://a:1'], ['socks5://b:1']] }
		]);
	});

	test('the last route without conditions is the one for the rest: it is told from the others, and a fork left with it alone is no fork', () => {
		const kinds = routeKinds(routingFixture);
		const reject = draft(actionTarget('reject'));
		expect(restOf([])).toBeNull();
		expect(restOf([reject])).toBeNull();
		// Only the last is: one before a route with conditions is a route like any other.
		const any = draft(HERE, []);
		expect(restOf([any, reject])).toBeNull();
		expect(restOf([reject, any])).toBe(any);
		expect(shape([newRest(WAY), newRest(HERE), newRest(actionTarget('reject'))])).toEqual([
			{ when: [], then: WAY, way: [['']] },
			{ when: [], then: HERE },
			{ when: [], then: 'action:reject' }
		]);

		// A way forked and left with the rest alone is as it was: the hops the rest went on
		// through, and the routes after them, are its own again, after those it kept.
		const way = [newHop(['socks5://a:1']), newHop(['socks5://b:1']), newHop(['socks5://c:1'])];
		const before = shape([{ ...draft(WAY, []), way, routes: [reject] }]);
		const routes = [reject];
		const added = splitWay(way, routes, 0, kinds);
		expect(way).toHaveLength(2);
		expect(routes).toHaveLength(2);
		// With the new route still there, nothing settles.
		settleFork(way, routes);
		expect(routes).toHaveLength(2);
		routes.splice(routes.indexOf(added), 1);
		settleFork(way, routes);
		expect(shape([{ ...draft(WAY, []), way, routes }])).toEqual(before);
		expect(routes).toEqual([reject]);

		// A rest that just leaves is no fork either; one that is refused, or connects directly, still
		// has to say so, and a route with conditions is one whatever is left beside it.
		const leaves = [newRest(HERE)];
		settleFork(way, leaves);
		expect(leaves).toEqual([]);
		const refused = [newRest(actionTarget('reject'))];
		settleFork(way, refused);
		expect(refused).toHaveLength(1);
		const alone = [reject];
		settleFork(way, alone);
		expect(alone).toEqual([reject]);
		expect(way).toHaveLength(3);

		// Saved, a last route that says nothing is left out, at every depth; one that says how the
		// rest goes on is not.
		const nested = { ...draft(WAY), way: [newHop(['socks5://a:1'])], routes: [newRest(HERE)] };
		expect(readRoutes([nested, newRest(HERE)], {})).toEqual([
			{ match: { port: ['443'] }, way: [{ lb: ['socks5://a:1'] }] }
		]);
		expect(readRoutes([reject, newRest(actionTarget('direct'))], {})).toEqual([
			{ match: { port: ['443'] }, action: 'reject' },
			{ action: 'direct' }
		]);
	});

	test('every route is visited in its order, those after a way before the next, and numbered by where it forks', () => {
		const seen: string[] = [];
		eachRoute(tree, (route) => seen.push(Object.keys(route.match ?? {}).join('+') || 'any'));
		expect(seen).toEqual(['port+domain', 'geoip', 'network+list', 'port', 'protocol', 'any']);
		const number = (routes: ReturnType<typeof outlineRoutes>): unknown[] =>
			routes.map((route) =>
				route.routes.length ? [route.number, number(route.routes)] : route.number
			);
		const outline = outlineRoutes(tree);
		expect(number(outline)).toEqual(['1', '2', ['3', ['3.1', '3.2']], '4']);
		expect(outline.map((route) => route.target)).toEqual([
			'action:reject',
			'action:direct',
			WAY,
			HERE
		]);
		expect(outline[2].conditions).toEqual([
			{ kind: 'list', values: ['gfw'] },
			{ kind: 'network', values: ['tcp'] }
		]);
		expect(outline[2].routes[0].way).toEqual([
			{ lb: ['ssh://osaka.example:22'] },
			{ lb: ['socks5://kobe-a.example:1080', 'socks5://kobe-b.example:1080'] }
		]);
	});

	test('the hops of the ways of the routes are numbered after those of the way they fork, as the server counts them', () => {
		expect(
			branchHops({ way: ['http://gate.example:1', 'http://entry.example:1'], routes: tree })
		).toEqual([
			{ index: 2, route: '3' },
			{ index: 3, route: '3.1' },
			{ index: 4, route: '3.1' }
		]);
		// A way without hops of its own forks at this machine.
		expect(branchHops({ routes: tree })[0]).toEqual({ index: 0, route: '3' });
		expect(branchHops(routedRulesFixture[0].forward)).toEqual([
			{ index: 1, route: '3' },
			{ index: 2, route: '3.1' }
		]);
		expect(branchHops({ way: ['http://gate.example:1'] })).toEqual([]);
		expect(branchHops(null)).toEqual([]);
	});
});

// The tree as the map lays it out: one leg a way, the hops of each named by what they dial.
describe('the legs of a way and what is picked of them', () => {
	const hosts = (hops: readonly HopDraft[]): string[] =>
		hops.map((hop) => new URL(hop.urls[0].value).hostname);
	const kinds = routeKinds(routingFixture);
	const drawn = () => {
		const hops = hopsFrom(['http://gate.example:1', 'http://entry.example:1']);
		const routes = routesDraftFrom(tree);
		return { hops, routes, legs: legsOf(hops, routes) };
	};

	test('every way of the tree is a leg, numbered by the route that owns it, and only what goes on through hops is one', () => {
		const { hops, routes, legs } = drawn();
		expect(legs.map((leg) => [leg.number, hosts(leg.hops), leg.preceded])).toEqual([
			['', ['gate.example', 'entry.example'], false],
			['3', ['tokyo.example'], true],
			['3.1', ['osaka.example', 'kobe-a.example'], true]
		]);
		expect(legs[0].owner).toBeNull();
		expect(legs[0].hops).toBe(hops);
		expect(legs[1].owner).toBe(routes[2]);
		expect(legs[2].owner).toBe(routes[2].routes[0]);
		expect(routeNumber(legs[0], 3)).toBe('4');
		expect(routeNumber(legs[1], 1)).toBe('3.2');
		expect(legOf(legs[1], 0)).toEqual(legs[2]);

		// A way with no hops of its own forks at this machine: the ways of its routes are dialed by it.
		expect(legsOf([], routes).map((leg) => leg.preceded)).toEqual([false, false, true]);

		// What a route that does not go on keeps of a way is no leg.
		routes[2].target = HERE;
		expect(legsOf(hops, routes).map((leg) => leg.number)).toEqual(['']);
	});

	test('a hop, a route and the rest of a fork are found where they are, and not once they are gone', () => {
		const { routes, legs } = drawn();
		const tokyo = routes[2].way[0];
		expect(findPicked(legs, { kind: 'hop', id: tokyo.id })).toEqual({
			kind: 'hop',
			leg: legs[1],
			index: 0,
			hop: tokyo
		});
		const inner = routes[2].routes[1];
		const found = findPicked(legs, { kind: 'route', id: inner.id });
		expect(found).toEqual({ kind: 'route', leg: legs[1], index: 1, route: inner, number: '3.2' });
		expect(pickedOf(found!)).toEqual({ kind: 'route', id: inner.id });

		// The rest of the fork of the rule is its last route, which has no conditions; picked by
		// its id it is still the rest. The fork after tokyo has none: its rest is no route yet.
		const rest = { kind: 'rest', leg: legs[0], route: routes[3], number: '4' };
		expect(findPicked(legs, { kind: 'rest', owner: null })).toEqual(rest);
		expect(findPicked(legs, { kind: 'route', id: routes[3].id })).toEqual(rest);
		expect(pickedOf(findPicked(legs, { kind: 'route', id: routes[3].id })!)).toEqual({
			kind: 'rest',
			owner: null
		});
		expect(findPicked(legs, { kind: 'rest', owner: routes[2].id })).toEqual({
			kind: 'rest',
			leg: legs[1],
			route: null,
			number: ''
		});

		// A way that does not fork has no rest, and what was taken out is not found.
		expect(findPicked(legs, { kind: 'rest', owner: inner.id })).toBeNull();
		expect(findPicked(legs, { kind: 'rest', owner: routes[2].routes[0].id })).toBeNull();
		expect(findPicked(legs, { kind: 'hop', id: -1 })).toBeNull();
		expect(findPicked(legs, { kind: 'route', id: -1 })).toBeNull();
		expect(findPicked(legs, null)).toBeNull();
		routes.splice(2, 1);
		const left = legsOf([], routes);
		expect(findPicked(left, { kind: 'hop', id: tokyo.id })).toBeNull();
		expect(findPicked(left, { kind: 'route', id: inner.id })).toBeNull();
	});

	test('a hop is added where connections pass it: after none of the hops is at the start of the way, which is written last', () => {
		const hops = hopsFrom(['http://exit.example:1', 'http://entry.example:1']);
		const first = addHopAt(hops, 0);
		expect(hops.indexOf(first)).toBe(2);
		const last = addHopAt(hops, 3);
		expect(hops.indexOf(last)).toBe(0);
		const middle = addHopAt(hops, 2);
		expect(hops.map((hop) => hop.id)).toEqual([
			last.id,
			hops[1].id,
			middle.id,
			hops[3].id,
			first.id
		]);
		expect(hosts([hops[1], hops[3]])).toEqual(['exit.example', 'entry.example']);
		const empty: HopDraft[] = [];
		expect(empty).toEqual([addHopAt(empty, 0)]);
	});

	test('a fork after the last hop is a route of the fork there, before the rest; one before it moves the hops from there on after it', () => {
		const { routes, legs } = drawn();
		// After both hops of the way of the rule, where it forks already.
		const added = forkAt(legs[0], 2, kinds, ['gfw']);
		expect(routes).toHaveLength(5);
		expect(routes.indexOf(added)).toBe(3);
		expect(restOf(routes)).toBe(routes[4]);
		expect(hosts(legs[0].hops)).toEqual(['gate.example', 'entry.example']);

		// After osaka and kobe, where nothing forks yet: the new route is all there is, and what it
		// does not match leaves there as before.
		const deep = forkAt(legs[2], 2, kinds);
		expect(legs[2].routes).toEqual([deep]);
		expect(restOf(legs[2].routes)).toBeNull();

		// After entry only, which connections pass first: gate, and the fork that came after it,
		// go on as the way of the rest of the new fork.
		const before = routes.slice();
		const early = forkAt(legs[0], 1, kinds);
		expect(hosts(legs[0].hops)).toEqual(['entry.example']);
		expect(routes).toHaveLength(2);
		expect(routes[0]).toBe(early);
		expect(routes[1].target).toBe(WAY);
		expect(routes[1].conditions).toEqual([]);
		expect(hosts(routes[1].way)).toEqual(['gate.example']);
		expect(routes[1].routes).toEqual(before);

		// At this machine, before every hop, all of them move.
		const start = forkAt(legs[0], 0, kinds);
		expect(legs[0].hops).toEqual([]);
		expect(routes[0]).toBe(start);
		expect(hosts(routes[1].way)).toEqual(['entry.example']);

		// Taking the new routes out again gives the way back as it was.
		routes.splice(0, 1);
		expect(settleFork(legs[0].hops, routes)).toBe(true);
		routes.splice(0, 1);
		expect(settleFork(legs[0].hops, routes)).toBe(true);
		expect(hosts(legs[0].hops)).toEqual(['gate.example', 'entry.example']);
		expect(routes).toEqual(before);
		expect(settleFork(legs[0].hops, routes)).toBe(false);
	});

	test('the first of the tree that does not read is the one to show: hops as connections pass them, then each route with its way', () => {
		const { hops, routes } = drawn();
		const errors: RouteErrors = {};
		expect(firstInvalid(hops, routes, errors)).toBeNull();

		const kobe = routes[2].routes[0].way[1];
		kobe.urls[1].value = 'kobe-b.example';
		routes[2].routes[1].conditions[0].value = '';
		readRoutes(routes, errors);
		expect(hopInvalid(kobe, errors)).toBe(true);
		expect(hopInvalid(routes[2].way[0], errors)).toBe(false);
		expect(routeInvalid(routes[2].routes[1], errors)).toBe(true);
		expect(routeInvalid(routes[2], errors)).toBe(false);
		// The hop is of the way of 3.1, which comes before 3.2.
		expect(firstInvalid(hops, routes, errors)).toEqual({ kind: 'hop', id: kobe.id });

		// A route comes before the hops of its own way, and after those of the way it forks.
		routes[2].conditions[0].value = ' ';
		const later: RouteErrors = {};
		readRoutes(routes, later);
		expect(firstInvalid(hops, routes, later)).toEqual({ kind: 'route', id: routes[2].id });
		hops[0].urls[0].value = 'gate.example';
		hops[1].urls[0].value = '';
		const all: RouteErrors = {};
		readWay(hops, all);
		readRoutes(routes, all);
		// entry is written last and passed first.
		expect(firstInvalid(hops, routes, all)).toEqual({ kind: 'hop', id: hops[1].id });

		// What a route that does not go on keeps of a way is not read, so nothing of it is marked.
		routes[2].target = actionTarget('reject');
		routes[2].conditions[0].value = 'gfw';
		const kept: RouteErrors = {};
		readRoutes(routes, kept);
		expect(firstInvalid([], routes, kept)).toBeNull();
	});
});

describe('conditions put together by not, and and or', () => {
	// What conditions read as on a line: kinds with their values, and the words between them.
	const reads = (match: Match): string =>
		conditionPieces(groupFrom(match))
			.map((piece) =>
				'op' in piece
					? { open: '(', close: ')', not: 'not', and: 'and', or: 'or' }[piece.op]
					: `${piece.kind}=${piece.values.join(',')}`
			)
			.join(' ');
	const saved = (match: Match): Match | undefined => {
		const errors: RouteErrors = {};
		const [route] = readRoutes(routesDraftFrom([{ match, action: 'direct' }]), errors);
		expect(errors).toEqual({});
		return route.match as Match | undefined;
	};

	test('a match is read into conditions, groups and negations, and saved as it was', () => {
		const match: Match = {
			network: ['tcp'],
			not: [{ geoip: ['cn', 'private'] }],
			or: [{ list: ['work'] }, { domain: ['*.example.com'], port: ['443'] }]
		};
		const group = groupFrom(match);
		expect(group.any).toBe(false);
		expect(group.conditions.map((condition) => [condition.kind, condition.not])).toEqual([
			['network', false],
			['geoip', true],
			['', false]
		]);
		const either = group.conditions[2].group!;
		expect(either.any).toBe(true);
		expect(either.conditions.map((condition) => condition.kind)).toEqual(['list', '']);
		expect(either.conditions[1].group!.any).toBe(false);
		expect(reads(match)).toBe(
			'network=tcp not geoip=cn,private ( list=work or ( domain=*.example.com and port=443 ) )'
		);
		expect(saved(match)).toEqual(match);
	});

	test('a match that is only alternatives is a route any of whose conditions will do', () => {
		const match: Match = { or: [{ domain: ['a.example'] }, { not: [{ port: ['22'] }] }] };
		const group = groupFrom(match);
		expect(group.any).toBe(true);
		expect(group.conditions.map((condition) => [condition.kind, condition.not])).toEqual([
			['domain', false],
			['port', true]
		]);
		expect(reads(match)).toBe('domain=a.example or not port=22');
		expect(saved(match)).toEqual(match);
	});

	test('a single match is read where a list of them is, and nested as deep as it is written', () => {
		expect(reads({ not: { or: [{ ip: '10.0.0.0/8' }, { ip: '172.16.0.0/12' }] } })).toBe(
			'not ( ip=10.0.0.0/8 or ip=172.16.0.0/12 )'
		);
		expect(saved({ not: { or: [{ ip: '10.0.0.0/8' }, { ip: '172.16.0.0/12' }] } })).toEqual({
			not: [{ or: [{ ip: ['10.0.0.0/8'] }, { ip: ['172.16.0.0/12'] }] }]
		});
		// What is not, not: a group of the one negation, negated.
		expect(saved({ not: [{ not: [{ port: ['22'] }] }] })).toEqual({
			not: [{ not: [{ port: ['22'] }] }]
		});
		// Two sets of alternatives: the second has to be met as well.
		const twice: Match = {
			and: [
				{ or: [{ port: ['80'] }, { port: ['443'] }] },
				{ or: [{ network: ['tcp'] }, { asn: ['13335'] }] }
			]
		};
		expect(saved(twice)).toEqual({
			or: [{ port: ['80'] }, { port: ['443'] }],
			and: [{ or: [{ network: ['tcp'] }, { asn: ['13335'] }] }]
		});
	});

	test('conditions as they are edited save as the match they are, and what is empty is marked', () => {
		const route = newRoute(routeKinds(null));
		route.target = HERE;
		const [domain] = route.conditions;
		domain.value = 'example.com';
		const port = { ...newCondition('port', '22'), not: true };
		const blank = newCondition('ip');
		route.conditions.push(
			port,
			newGroup({ any: true, conditions: [newCondition('list', 'work'), blank] })
		);
		const errors: RouteErrors = {};
		expect(readRoutes([route], errors)).toEqual([
			{
				match: {
					domain: ['example.com'],
					not: [{ port: ['22'] }],
					or: [{ list: ['work'] }, { ip: [] }]
				}
			}
		]);
		expect(errors.routeValues).toEqual({ [blank.id]: 'routeValueRequired' });
		expect(routeInvalid(route, errors)).toBe(true);
		expect(firstInvalid([], [route], errors)).toEqual({ kind: 'route', id: route.id });
		// Any of them, at the top.
		route.any = true;
		blank.value = '10.0.0.0/8';
		expect(readRoutes([route], {})).toEqual([
			{
				match: {
					or: [
						{ domain: ['example.com'] },
						{ not: [{ port: ['22'] }] },
						{ or: [{ list: ['work'] }, { ip: ['10.0.0.0/8'] }] }
					]
				}
			}
		]);
		// A kind is named once among the conditions put together in one place.
		expect(unusedKind({ any: false, conditions: [newCondition('domain')] }, routeKinds(null))).toBe(
			'list'
		);
	});

	test('the outline of a route reads its conditions the same way', () => {
		const [outline, rest] = outlineRoutes([
			{ match: { or: [{ geoip: 'cn' }, { not: { network: 'udp' } }] }, action: 'direct' },
			{}
		]);
		expect(outline.conditions).toEqual([
			{ kind: 'geoip', values: ['cn'] },
			{ op: 'or' },
			{ op: 'not' },
			{ kind: 'network', values: ['udp'] }
		]);
		expect(rest.conditions).toEqual([]);
	});
});
