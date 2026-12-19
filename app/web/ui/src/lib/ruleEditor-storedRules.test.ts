import { describe, expect, test } from 'vitest';
import { nodeIndex } from './nodeIndex.svelte';
import { rulesFixture, virtualRulesFixture } from '../../e2e/fixtures/api';
import {
	draftFrom,
	emptyDraft,
	newHop,
	readRule,
	type DraftErrors,
	type ReadContext,
	type RuleDraft
} from './ruleEditor';
import type { Address, Rule } from './types';

const [office] = rulesFixture;

describe('readRule with the stored rules', () => {
	const context = (
		others: readonly Rule[],
		self: string | null = null,
		webUI: Address | null = { host: '127.0.0.1', port: 1088 }
	): ReadContext => ({ others, self, webUI });
	const errorsOf = (draft: RuleDraft, ctx?: ReadContext): DraftErrors => {
		const result = readRule(draft, ctx);
		return result.ok ? {} : result.errors;
	};
	const listenOn = (host: string, port: string): RuleDraft => {
		const draft = emptyDraft();
		draft.name = 'r';
		draft.listen.host = host;
		draft.listen.port = port;
		return draft;
	};

	test('names must not contain "/", be "." or "..", or repeat another rule; the saved name itself is no clash', () => {
		const draft = draftFrom(office);
		draft.name = 'a/b';
		expect(errorsOf(draft)).toEqual({ name: 'ruleNameSlash' });
		expect(errorsOf(draft, context(rulesFixture, 'office'))).toEqual({ name: 'ruleNameSlash' });
		// The API addresses a rule by its name in the URL, where these resolve away.
		for (const name of ['.', ' .. ']) {
			draft.name = name;
			expect(errorsOf(draft)).toEqual({ name: 'ruleNameDots' });
		}
		draft.name = '...';
		expect(errorsOf(draft)).toEqual({});
		draft.name = ' mirror ';
		expect(errorsOf(draft)).toEqual({});
		expect(errorsOf(draft, context(rulesFixture, 'office'))).toEqual({ name: 'ruleNameTaken' });
		draft.name = 'office';
		expect(errorsOf(draft, context(rulesFixture, 'office'))).toEqual({});
		// A copy has no saved name: the source is a peer for both its name and its address.
		expect(errorsOf(draft, context(rulesFixture))).toEqual({
			name: 'ruleNameTaken',
			listenPort: 'listenAddressTaken',
			listenAddressOwner: 'office'
		});
	});

	test('a listen address clashes with enabled, locally bound rules on the same host:port', () => {
		const taken = { listenPort: 'listenAddressTaken', listenAddressOwner: 'mirror' };
		expect(errorsOf(listenOn('127.0.0.1', '18098'), context(rulesFixture))).toEqual(taken);
		expect(errorsOf(listenOn('', ' 18098 '), context(rulesFixture))).toEqual(taken);
		expect(errorsOf(listenOn('127.0.0.1', '18098'))).toEqual({});
		// Names are compared as spelled, never resolved.
		expect(errorsOf(listenOn('localhost', '18098'), context(rulesFixture))).toEqual({});
		expect(errorsOf(listenOn('0.0.0.0', '18098'), context(rulesFixture))).toEqual({});
		// lab is disabled and db-tunnel listens through a hop; neither holds its port here.
		expect(errorsOf(listenOn('127.0.0.1', '18100'), context(rulesFixture))).toEqual({});
		expect(errorsOf(listenOn('0.0.0.0', '18099'), context(rulesFixture))).toEqual({});
		// Nor does a disabled or remote draft, or one on port 0.
		const disabled = listenOn('127.0.0.1', '18098');
		disabled.enabled = false;
		expect(errorsOf(disabled, context(rulesFixture))).toEqual({});
		const remote = listenOn('127.0.0.1', '18098');
		remote.listen.way = [newHop(['ssh://ops@edge.example:22'])];
		expect(errorsOf(remote, context(rulesFixture))).toEqual({});
		const anyPort = { name: 'z', listen: { host: '', port: 0 }, forward: {} };
		expect(errorsOf(listenOn('', '0'), context([anyPort, ...rulesFixture]))).toEqual({});
		// Addresses are compared as Go's net.JoinHostPort spells them: brackets are added to any host
		// with ':', so '[::1]' and '::1' are different addresses, as they are to the server.
		const six: Rule = { name: 'six', listen: { host: '::1', port: 18300 }, forward: {} };
		expect(errorsOf(listenOn('::1', '18300'), context([six]))).toEqual({
			listenPort: 'listenAddressTaken',
			listenAddressOwner: 'six'
		});
		expect(errorsOf(listenOn('[::1]', '18300'), context([six]))).toEqual({});
		expect(errorsOf(listenOn('127.0.0.1', '18300'), context([six]))).toEqual({});
		const bracketed: Rule = { name: 'b6', listen: { host: '[::1]', port: 18300 }, forward: {} };
		expect(errorsOf(listenOn('[::1]', '18300'), context([bracketed]))).toEqual({
			listenPort: 'listenAddressTaken',
			listenAddressOwner: 'b6'
		});
		expect(errorsOf(listenOn('::1', '18300'), context([bracketed]))).toEqual({});
		// An invalid port is reported as such before any clash.
		expect(errorsOf(listenOn('127.0.0.1', 'junk'), context(rulesFixture))).toEqual({
			listenPort: 'invalidPort'
		});
	});

	test('the web UI clashes by its configured address once its port is set; port 0, another host spelling or an unknown address never does', () => {
		expect(errorsOf(listenOn('127.0.0.1', '1088'), context(rulesFixture))).toEqual({
			listenPort: 'listenAddressWebUI'
		});
		expect(errorsOf(listenOn('', '1088'), context(rulesFixture))).toEqual({
			listenPort: 'listenAddressWebUI'
		});
		expect(errorsOf(listenOn('0.0.0.0', '1088'), context(rulesFixture))).toEqual({});
		expect(errorsOf(listenOn('127.0.0.1', '1088'), context(rulesFixture, null, null))).toEqual({});
		// What Validate compares is the configured address, not the one the runtime bound: a wildcard
		// web UI beside a loopback rule, or one on port 0 beside a rule on its ephemeral port, passes.
		const wildcard = { host: '0.0.0.0', port: 1088 };
		expect(errorsOf(listenOn('127.0.0.1', '1088'), context(rulesFixture, null, wildcard))).toEqual(
			{}
		);
		const ephemeral = { host: '127.0.0.1', port: 0 };
		expect(
			errorsOf(listenOn('127.0.0.1', '18080'), context(rulesFixture, null, ephemeral))
		).toEqual({});
		expect(errorsOf(listenOn('127.0.0.1', '1088'), context(rulesFixture, null, ephemeral))).toEqual(
			{}
		);
		// IPv6 hosts follow net.JoinHostPort on both sides.
		const six = { host: '::1', port: 1088 };
		expect(errorsOf(listenOn('::1', '1088'), context(rulesFixture, null, six))).toEqual({
			listenPort: 'listenAddressWebUI'
		});
		expect(errorsOf(listenOn('[::1]', '1088'), context(rulesFixture, null, six))).toEqual({});
		const bracketed = { host: '[::1]', port: 1088 };
		expect(errorsOf(listenOn('::1', '1088'), context(rulesFixture, null, bracketed))).toEqual({});
		expect(errorsOf(listenOn('[::1]', '1088'), context(rulesFixture, null, bracketed))).toEqual({
			listenPort: 'listenAddressWebUI'
		});
		// A rule wins over the web UI in naming the owner.
		const same: Rule = { name: 'ui-twin', listen: { host: '127.0.0.1', port: 1088 }, forward: {} };
		expect(errorsOf(listenOn('127.0.0.1', '1088'), context([same]))).toEqual({
			listenPort: 'listenAddressTaken',
			listenAddressOwner: 'ui-twin'
		});
	});

	test('a virtual listen clashes with an enabled rule on the same channel, on the channel field', () => {
		const draft = emptyDraft();
		draft.name = 'r';
		draft.listen.kind = 'virtual';
		draft.listen.virtual = ' exit ';
		expect(errorsOf(draft, context(virtualRulesFixture))).toEqual({
			listenVirtual: 'listenAddressTaken',
			listenAddressOwner: 'shared-exit'
		});
		expect(errorsOf(draft, context(virtualRulesFixture, 'shared-exit'))).toEqual({});
		const off = structuredClone(virtualRulesFixture);
		off[0].disabled = true;
		expect(errorsOf(draft, context(off))).toEqual({});
		draft.listen.virtual = 'other';
		expect(errorsOf(draft, context(virtualRulesFixture))).toEqual({});
		// A hidden port draft never takes part.
		draft.listen.port = '18098';
		expect(errorsOf(draft, context(rulesFixture))).toEqual({});
	});

	test('hop URLs need a scheme as Go parses one; blank rows are dropped or, alone in a hop, refused', () => {
		const check = (value: string, side: 'listen' | 'forward' = 'forward') => {
			const draft = listenOn('127.0.0.1', '18400');
			draft[side].way = [newHop([value])];
			const result = readRule(draft);
			return result.ok ? null : result.errors.urls?.[draft[side].way[0].urls[0].id];
		};
		for (const url of [
			'socks5://h:1',
			'cmd:nc %h %p',
			'ssh://u@h',
			'nc:ssh jump',
			'SOCKS5://H:1',
			'ss://aes-256-gcm:pass@host:8388',
			'host:1080',
			' socks5://h:1 '
		]) {
			expect(check(url), url).toBeNull();
			expect(check(url, 'listen'), url).toBeNull();
		}
		for (const url of ['127.0.0.1:1080', '//x', '/just/a/path', ':1080', 'a_b:1']) {
			expect(check(url), url).toBe('hopUrlNoScheme');
			expect(check(url, 'listen'), url).toBe('hopUrlNoScheme');
		}
		// A row without a scheme names a node: one the index knows, as the server has them.
		for (const url of ['x', 'edge.example']) {
			expect(check(url), url).toBe('nodes.hopUnknown');
		}
		nodeIndex.set({
			nodes: [{ name: 'x', entries: ['socks5://x:1'] }],
			ssh_config: {},
			ssh_nodes: [{ name: 'edge.example', entries: ['ssh://edge.example:22'] }],
			users: {}
		});
		expect(check('x')).toBeNull();
		expect(check('edge.example', 'listen')).toBeNull();
		nodeIndex.set({ nodes: [], ssh_config: {}, ssh_nodes: [], users: {} });
		expect(check(' ')).toBe('hopUrlEmpty');
		expect(check('', 'listen')).toBe('hopUrlEmpty');
		// Every offending row is reported at once, by id, on both sides.
		const draft = listenOn('127.0.0.1', '18400');
		draft.listen.way = [newHop(['edge.example', 'ssh://ops@edge.example:22'])];
		draft.forward.way = [newHop(['', 'socks5://h:1']), newHop(['  '])];
		expect(errorsOf(draft)).toEqual({
			urls: {
				[draft.listen.way[0].urls[0].id]: 'nodes.hopUnknown',
				[draft.forward.way[1].urls[0].id]: 'hopUrlEmpty'
			}
		});
		// Hops hidden by a virtual endpoint are neither sent nor checked.
		draft.listen.kind = 'virtual';
		draft.listen.virtual = 'entry';
		draft.mode = 'forward';
		draft.target.kind = 'virtual';
		draft.target.virtual = 'exit';
		expect(errorsOf(draft)).toEqual({});
	});
});
