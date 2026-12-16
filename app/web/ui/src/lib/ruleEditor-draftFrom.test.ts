import { describe, expect, test } from 'vitest';
import { rulesFixture } from '../../e2e/fixtures/api';
import { urlsOf } from '../test/libHarness';
import { draftFrom, emptyDraft, newHop, snapshot } from './ruleEditor';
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
});
