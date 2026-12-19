import { describe, expect, test } from 'vitest';
import { rulesFixture } from '../../e2e/fixtures/api';
import { urlsOf } from '../test/libHarness';
import { draftFrom, emptyDraft, newHop, readRule, snapshot } from './ruleEditor';
import type { Rule } from './types';

const [office, mirror, dbTunnel, lab] = rulesFixture;

describe('draftFrom', () => {
	test('deep-copies a proxy rule into editable strings with unique ids per hop and URL', () => {
		const draft = draftFrom(office);
		expect(draft.name).toBe('office');
		expect(draft.enabled).toBe(true);
		expect(draft.mode).toBe('proxy');
		expect(draft.listen).toMatchObject({
			host: '127.0.0.1',
			port: '18097',
			username: '',
			password: '',
			way: []
		});
		expect(draft.target).toEqual({ kind: 'address', host: '', port: '', virtual: '' });
		expect(urlsOf(draft, 'forward')).toEqual([
			['socks5://demo:placeholder@hop-a.example:1080'],
			['ssh://ops@bastion.example:22', 'ssh://ops@bastion-2.example:22']
		]);
		const ids = draft.forward.way.flatMap((hop) => [hop.id, ...hop.urls.map((url) => url.id)]);
		expect(new Set(ids).size).toBe(ids.length);
		draft.forward.way[0].urls[0].value = 'changed';
		expect(office.forward.way?.[0]).toBe('socks5://demo:placeholder@hop-a.example:1080');
	});

	test('forward rules expose the target; listen-through hops and credentials come along', () => {
		expect(draftFrom(mirror)).toMatchObject({
			mode: 'forward',
			target: { host: '10.0.0.5', port: '5432' }
		});
		const tunnel = draftFrom(dbTunnel);
		expect(tunnel.mode).toBe('forward');
		expect(tunnel.target).toEqual({
			kind: 'address',
			host: '127.0.0.1',
			port: '5432',
			virtual: ''
		});
		expect(urlsOf(tunnel, 'listen')).toEqual([['ssh://ops@edge.example:22']]);
		expect(urlsOf(tunnel, 'forward')).toEqual([]);
		expect(draftFrom(lab)).toMatchObject({
			enabled: false,
			mode: 'proxy',
			listen: { username: 'demo', password: 'placeholder' }
		});
	});

	test('a missing forward host becomes an empty field and a bare "a|b" node splits', () => {
		const rule: Rule = {
			name: 'x',
			listen: { host: '', port: 0, way: null },
			forward: { port: 8080, way: ['ssh://a:22|ssh://b:22'] }
		};
		const draft = draftFrom(rule);
		expect(draft.listen.host).toBe('');
		expect(draft.target).toEqual({ kind: 'address', host: '', port: '8080', virtual: '' });
		expect(urlsOf(draft, 'forward')).toEqual([['ssh://a:22', 'ssh://b:22']]);
	});

	test('emptyDraft is a proxy rule on 127.0.0.1:0 without hops, as the legacy new-rule form', () => {
		const draft = emptyDraft();
		expect(draft).toMatchObject({
			name: '',
			enabled: true,
			mode: 'proxy',
			listen: { host: '127.0.0.1', port: '0', username: '', password: '', way: [] },
			target: { kind: 'address', host: '', port: '', virtual: '' },
			forward: { way: [] }
		});
		expect(draft.listen).not.toHaveProperty('cipher');
	});
});

describe('snapshot', () => {
	test('ignores ids, so a re-read draft is clean while edits and reorders are dirty', () => {
		const before = snapshot(draftFrom(office));
		expect(snapshot(draftFrom(office))).toBe(before);
		const edited = draftFrom(office);
		edited.forward.way[0].urls[0].value += 'x';
		expect(snapshot(edited)).not.toBe(before);
		const reordered = draftFrom(office);
		reordered.forward.way.reverse();
		expect(snapshot(reordered)).not.toBe(before);
		const extraHop = draftFrom(office);
		extraHop.forward.way.push(newHop());
		expect(snapshot(extraHop)).not.toBe(before);
		expect(before).not.toContain('"id"');
	});

	test('reads the routes that fork the way of a proxy rule back as they were, but a last one that says nothing, until it becomes a forward', () => {
		const routes: Rule['forward']['routes'] = [
			{ match: { domain: ['ads.example'], port: '443' }, action: 'reject' },
			{ match: { geoip: ['cn', 'private'] }, action: 'direct' },
			{
				match: { list: 'streaming' },
				way: ['http://tokyo.example:8080'],
				routes: [{ match: { port: '22' }, way: ['ssh://osaka.example:22'] }]
			},
			{}
		];
		const rule: Rule = { ...office, forward: { ...office.forward, routes } };
		const draft = draftFrom(rule);
		const rows = (drafts: typeof draft.forward.routes): unknown[] =>
			drafts.map((route) => [
				route.conditions.map((condition) => [condition.kind, condition.value]),
				route.target,
				...(route.way.length ? [route.way.map((hop) => hop.urls.map((url) => url.value))] : []),
				...(route.routes.length ? [rows(route.routes)] : [])
			]);
		expect(rows(draft.forward.routes)).toEqual([
			[
				[
					['domain', 'ads.example'],
					['port', '443']
				],
				'action:reject'
			],
			[[['geoip', 'cn, private']], 'action:direct'],
			[
				[['list', 'streaming']],
				'way',
				[['http://tokyo.example:8080']],
				[[[['port', '22']], 'way', [['ssh://osaka.example:22']]]]
			],
			[[], 'here']
		]);
		const saved = readRule(draft);
		// A kind written with one value is saved as a list of one, and a hop as its balanced URLs.
		expect(saved.ok && saved.rule.forward.routes).toEqual([
			{ match: { domain: ['ads.example'], port: ['443'] }, action: 'reject' },
			{ match: { geoip: ['cn', 'private'] }, action: 'direct' },
			{
				match: { list: ['streaming'] },
				way: [{ lb: ['http://tokyo.example:8080'] }],
				routes: [{ match: { port: ['22'] }, way: [{ lb: ['ssh://osaka.example:22'] }] }]
			}
			// The last route says nothing a fork does not do without it: it is not written again.
		]);
		expect(saved.ok && saved.rule).not.toHaveProperty('routes');
		// Routes are content: a draft of other routes is another draft, whatever its row ids.
		expect(snapshot(draft)).not.toBe(snapshot(draftFrom(office)));
		expect(snapshot(draft)).toBe(snapshot(draftFrom(rule)));
		const deeper = draftFrom(rule);
		deeper.forward.routes[2].routes[0].way[0].urls[0].value += 'x';
		expect(snapshot(deeper)).not.toBe(snapshot(draft));
		expect(draftFrom(office).forward.routes).toEqual([]);
		const plain = readRule(draftFrom(office));
		expect(plain.ok && plain.rule.forward).not.toHaveProperty('routes');
		// A hop of a route without a usable URL keeps the rule from being read.
		const broken = draftFrom(rule);
		const url = broken.forward.routes[2].routes[0].way[0].urls[0];
		url.value = '127.0.0.1:22';
		const failed = readRule(broken);
		expect(!failed.ok && failed.errors.urls).toEqual({ [url.id]: 'hopUrlNoScheme' });
		draft.mode = 'forward';
		draft.target = { kind: 'address', host: '', port: '5432', virtual: '' };
		const forward = readRule(draft);
		expect(forward.ok && forward.rule.forward).not.toHaveProperty('routes');
	});
});
