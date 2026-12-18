import { describe, expect, test } from 'vitest';
import { LEGACY, row } from '../test/libHarness';
import { draftFrom, emptyDraft, newHop, readRule, type RuleDraft } from './ruleEditor';
import type { Rule } from './types';

describe('readRule', () => {
	const valid = (mutate: (draft: RuleDraft) => void): Rule => {
		const draft = emptyDraft();
		draft.name = 'r';
		mutate(draft);
		const result = readRule(draft);
		if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
		return result.rule;
	};

	test('a proxy rule trims the name and host and omits target, credentials and empty ways', () => {
		const draft = emptyDraft();
		draft.name = ' office ';
		draft.listen.host = ' 0.0.0.0 ';
		draft.listen.port = '18097';
		expect(readRule(draft)).toEqual({
			ok: true,
			rule: {
				name: 'office',
				listen: { host: '0.0.0.0', port: 18097, protocols: LEGACY },
				forward: {}
			}
		});
	});

	test('credentials are sent verbatim for proxy rules and excluded for forward rules', () => {
		const proxy = valid((draft) => {
			draft.listen.username = 'demo';
			draft.listen.password = ' p@ss ';
		});
		expect(proxy.listen).toEqual({
			host: '127.0.0.1',
			port: 0,
			username: 'demo',
			password: ' p@ss ',
			protocols: LEGACY
		});
		const passwordOnly = valid((draft) => {
			draft.listen.password = 'secret';
			for (const entry of draft.listen.protocols) entry.enabled = entry.type === 'socks4';
			row(draft, 'socks4').custom = true;
			row(draft, 'socks4').username = 'legacy';
		});
		expect(passwordOnly.listen).toEqual({
			host: '127.0.0.1',
			port: 0,
			password: 'secret',
			protocols: [{ type: 'socks4', username: 'legacy' }]
		});
		const forward = valid((draft) => {
			draft.listen.username = 'demo';
			draft.listen.password = 'placeholder';
			draft.mode = 'forward';
			draft.target.port = '5432';
		});
		expect(forward.listen).toEqual({ host: '127.0.0.1', port: 0 });
		expect(forward.forward).toEqual({ port: 5432 });
	});

	test('forward rules carry the trimmed target host only when given', () => {
		const rule = valid((draft) => {
			draft.mode = 'forward';
			draft.target.host = ' 10.0.0.5 ';
			draft.target.port = '5432';
		});
		expect(rule.forward).toEqual({ host: '10.0.0.5', port: 5432 });
	});

	test('a proxy rule never sends the target even if the fields still hold values', () => {
		const rule = valid((draft) => {
			draft.target.host = '10.0.0.5';
			draft.target.port = '5432';
		});
		expect(rule.forward).toEqual({});
	});

	test('disabled is present only when the rule is disabled', () => {
		expect(valid(() => {})).not.toHaveProperty('disabled');
		expect(valid((draft) => (draft.enabled = false)).disabled).toBe(true);
	});

	test('ways trim URLs and drop blank rows beside a URL and hops without rows; a hop left blank is an error', () => {
		const rule = valid((draft) => {
			draft.listen.way = [newHop(['ssh://ops@edge.example:22 '])];
			draft.forward.way = [
				newHop([' socks5://hop-a.example:1080', '', 'ssh://ops@bastion.example:22', '  ']),
				newHop([])
			];
		});
		expect(rule.listen.way).toEqual([{ lb: ['ssh://ops@edge.example:22'] }]);
		expect(rule.forward.way).toEqual([
			{ lb: ['socks5://hop-a.example:1080', 'ssh://ops@bastion.example:22'] }
		]);
		expect(valid((draft) => (draft.forward.way = [newHop([])])).forward).toEqual({});
		// Unlike a blank row beside a URL, a hop whose rows are all blank is a mistake, not a no-op.
		const blank = emptyDraft();
		blank.name = 'r';
		blank.forward.way = [newHop(['', '  ']), newHop(['socks5://hop-a.example:1080'])];
		const [first, second] = blank.forward.way[0].urls;
		expect(readRule(blank)).toEqual({
			ok: false,
			errors: { urls: { [first.id]: 'hopUrlEmpty', [second.id]: 'hopUrlEmpty' } }
		});
	});

	test('reports every invalid field at once with the legacy messages', () => {
		const draft = emptyDraft();
		draft.name = '   ';
		draft.listen.port = '65536';
		draft.mode = 'forward';
		draft.target.port = '0';
		expect(readRule(draft)).toEqual({
			ok: false,
			errors: {
				name: 'ruleNameRequired',
				listenPort: 'invalidPort',
				targetPort: 'invalidForwardPort'
			}
		});
	});

	test('ports must be whole numbers; listen allows 0 and forward starts at 1', () => {
		const listenPort = (value: string) => {
			const draft = emptyDraft();
			draft.name = 'r';
			draft.listen.port = value;
			const result = readRule(draft);
			return result.ok ? result.rule.listen.port : result.errors.listenPort;
		};
		expect(listenPort('0')).toBe(0);
		expect(listenPort(' 1080 ')).toBe(1080);
		expect(listenPort('65535')).toBe(65535);
		for (const bad of ['', ' ', 'abc', '-1', '65536', '1.5', '1e3x']) {
			expect(listenPort(bad)).toBe('invalidPort');
		}
		const targetPort = (value: string) => {
			const draft = emptyDraft();
			draft.name = 'r';
			draft.mode = 'forward';
			draft.target.port = value;
			const result = readRule(draft);
			return result.ok ? result.rule.forward.port : result.errors.targetPort;
		};
		expect(targetPort('1')).toBe(1);
		expect(targetPort('0')).toBe('invalidForwardPort');
		expect(targetPort('')).toBe('invalidForwardPort');
		expect(targetPort('70000')).toBe('invalidForwardPort');
		// The target port is not validated while the rule is a proxy.
		const proxy = emptyDraft();
		proxy.name = 'r';
		proxy.target.port = 'junk';
		expect(readRule(proxy).ok).toBe(true);
	});
	test('the DNS group the rule names goes with its forward, but for a virtual target, which dials no domain', () => {
		const stored: Rule = {
			name: 'r',
			listen: { host: '127.0.0.1', port: 0, protocols: LEGACY },
			forward: { dns: 'remote' }
		};
		const draft = draftFrom(stored);
		expect(draft.forward.dns).toBe('remote');
		expect(readRule(draft)).toEqual({ ok: true, rule: stored });
		const forwarded = valid((draft) => {
			draft.forward.dns = 'remote';
			draft.mode = 'forward';
			draft.target.host = 'db.example';
			draft.target.port = '5432';
		});
		expect(forwarded.forward).toEqual({ host: 'db.example', port: 5432, dns: 'remote' });
		const virtual = valid((draft) => {
			draft.forward.dns = 'remote';
			draft.mode = 'forward';
			draft.target.kind = 'virtual';
			draft.target.virtual = 'chan';
		});
		expect(virtual.forward).toEqual({ virtual: 'chan' });
		expect(valid(() => {}).forward).toEqual({});
	});
});
