import { describe, expect, test } from 'vitest';
import { rulesFixture } from '../../e2e/fixtures/api';
import { LEGACY, row } from '../test/libHarness';
import { draftFrom, emptyDraft, PROTOCOLS, readRule, snapshot, type RuleDraft } from './ruleEditor';
import type { Rule } from './types';

const [office, , , lab] = rulesFixture;

describe('listen protocols', () => {
	const read = (draft: RuleDraft) => {
		const result = readRule(draft);
		if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
		return result.rule;
	};
	const errorsOf = (draft: RuleDraft) => {
		const result = readRule(draft);
		return result.ok ? {} : result.errors;
	};
	const enabledTypes = (draft: RuleDraft) =>
		draft.listen.protocols.filter((entry) => entry.enabled).map((entry) => entry.type);
	const proxy = (listen: Partial<Rule['listen']>): Rule => ({
		name: 'r',
		listen: { host: '127.0.0.1', port: 18200, ...listen },
		forward: {}
	});

	test('PROTOCOLS is the fixed row order with the credential fields each scheme takes', () => {
		expect(PROTOCOLS.map((entry) => [entry.type, entry.label, [...entry.fields]])).toEqual([
			['http', 'HTTP', ['username', 'password']],
			['socks5', 'SOCKS5', ['username', 'password']],
			['socks4', 'SOCKS4', ['username']],
			['ssh', 'SSH', ['username', 'password']],
			['ss', 'Shadowsocks', ['password']]
		]);
	});

	test('a rule without protocols drafts the legacy four enabled and Shadowsocks off with a default cipher', () => {
		for (const rule of [office, lab, proxy({ protocols: [] }), proxy({ protocols: null })]) {
			const draft = draftFrom(rule);
			expect(draft.listen.protocols.map((entry) => entry.type)).toEqual(
				PROTOCOLS.map((entry) => entry.type)
			);
			expect(enabledTypes(draft)).toEqual(['http', 'socks5', 'socks4', 'ssh']);
			for (const entry of draft.listen.protocols) {
				expect(entry).toMatchObject({ custom: false, username: '', password: '' });
			}
			expect(row(draft, 'ss').cipher).toBe('aes-256-gcm');
			expect(row(draft, 'http').cipher).toBe('');
		}
		expect(enabledTypes(emptyDraft())).toEqual(['http', 'socks5', 'socks4', 'ssh']);
	});

	test('a legacy flat cipher enables the Shadowsocks row and lands in it, keeping the shared password', () => {
		const draft = draftFrom(proxy({ password: 'placeholder', cipher: 'aes-128-gcm' }));
		expect(enabledTypes(draft)).toEqual(['http', 'socks5', 'socks4', 'ssh', 'ss']);
		expect(row(draft, 'ss')).toEqual({
			type: 'ss',
			enabled: true,
			custom: false,
			username: '',
			password: '',
			cipher: 'aes-128-gcm'
		});
		expect(draft.listen).toMatchObject({ username: '', password: 'placeholder' });
		expect(draft.listen).not.toHaveProperty('cipher');
		// An alias the backend accepts is kept as text rather than dropped.
		expect(row(draftFrom(proxy({ password: 'p', cipher: 'AES_256_GCM' })), 'ss').cipher).toBe(
			'AES_256_GCM'
		);
	});

	test('an explicit list enables exactly its entries; own credentials mark the row custom, an ss cipher may still come from the flat field', () => {
		const draft = draftFrom(
			proxy({
				username: 'demo',
				password: 'placeholder',
				cipher: 'aes-128-gcm',
				protocols: [
					{ type: 'ss', password: 'own' },
					{ type: 'socks4', username: 'legacy-user' },
					{ type: 'http' }
				]
			})
		);
		expect(enabledTypes(draft)).toEqual(['http', 'socks4', 'ss']);
		expect(row(draft, 'http')).toMatchObject({ custom: false, username: '', password: '' });
		expect(row(draft, 'socks4')).toMatchObject({ custom: true, username: 'legacy-user' });
		expect(row(draft, 'ss')).toMatchObject({
			custom: true,
			password: 'own',
			cipher: 'aes-128-gcm'
		});
		expect(row(draft, 'socks5')).toMatchObject({ enabled: false, custom: false });
		const explicit = draftFrom(
			proxy({ protocols: [{ type: 'ss', password: 'own', cipher: 'chacha20-ietf-poly1305' }] })
		);
		expect(enabledTypes(explicit)).toEqual(['ss']);
		expect(row(explicit, 'ss').cipher).toBe('chacha20-ietf-poly1305');
	});

	test('a proxy rule always spells out its enabled protocols; one checked row is a single-protocol port', () => {
		const draft = emptyDraft();
		draft.name = 'r';
		expect(read(draft).listen.protocols).toEqual(LEGACY);
		for (const entry of draft.listen.protocols) entry.enabled = entry.type === 'socks5';
		expect(read(draft).listen).toEqual({
			host: '127.0.0.1',
			port: 0,
			protocols: [{ type: 'socks5' }]
		});
	});

	test('custom rows send only their non-empty fields; inheriting rows send the bare type even when they hold text', () => {
		const draft = emptyDraft();
		draft.name = 'r';
		draft.listen.username = 'demo';
		draft.listen.password = 'placeholder';
		Object.assign(row(draft, 'http'), { custom: true, username: 'web', password: 'web-pass' });
		Object.assign(row(draft, 'socks5'), { custom: true, username: 'only-user' });
		Object.assign(row(draft, 'socks4'), { custom: false, username: 'typed', password: 'typed' });
		expect(read(draft).listen).toEqual({
			host: '127.0.0.1',
			port: 0,
			username: 'demo',
			password: 'placeholder',
			protocols: [
				{ type: 'http', username: 'web', password: 'web-pass' },
				{ type: 'socks5', username: 'only-user' },
				{ type: 'socks4' },
				{ type: 'ssh' }
			]
		});
	});

	test('Shadowsocks sends its cipher in its own entry, never a flat listen.cipher, with the shared or its own password', () => {
		const draft = emptyDraft();
		draft.name = 'r';
		draft.listen.password = 'placeholder';
		row(draft, 'ss').enabled = true;
		const shared = read(draft).listen;
		expect(shared).not.toHaveProperty('cipher');
		expect(shared).toMatchObject({
			password: 'placeholder',
			protocols: [...LEGACY, { type: 'ss', cipher: 'aes-256-gcm' }]
		});
		// With its own password the shared one no longer serves ss, so it needs a username.
		draft.listen.username = 'demo';
		Object.assign(row(draft, 'ss'), { custom: true, password: 'own', cipher: 'AES_256_GCM' });
		expect(read(draft).listen.protocols?.at(-1)).toEqual({
			type: 'ss',
			password: 'own',
			cipher: 'AES_256_GCM'
		});
	});

	test('a legacy password-and-cipher rule migrates to an explicit list that reads back to the same draft', () => {
		const legacy = proxy({ password: 'placeholder', cipher: 'aes-256-gcm' });
		const draft = draftFrom(legacy);
		const rule = read(draft);
		expect(rule.listen).toEqual({
			host: '127.0.0.1',
			port: 18200,
			password: 'placeholder',
			protocols: [...LEGACY, { type: 'ss', cipher: 'aes-256-gcm' }]
		});
		expect(snapshot(draftFrom(rule))).toBe(snapshot(draft));
		const explicit = proxy({
			username: 'demo',
			password: 'placeholder',
			protocols: [
				{ type: 'socks4', username: 'legacy-user', password: 'kept' },
				{ type: 'ss', password: 'own', cipher: 'aes-128-gcm' }
			]
		});
		// Stored fields the form does not expose (a SOCKS4 password) survive the round trip.
		expect(read(draftFrom(explicit))).toEqual(explicit);
	});

	test('a forward rule omits protocols and credentials while the rows keep their drafts', () => {
		const draft = draftFrom(proxy({ password: 'placeholder', cipher: 'aes-256-gcm' }));
		Object.assign(row(draft, 'http'), { custom: true, username: 'web' });
		draft.mode = 'forward';
		draft.target.port = '5432';
		expect(read(draft).listen).toEqual({ host: '127.0.0.1', port: 18200 });
		draft.mode = 'proxy';
		expect(read(draft).listen.protocols).toEqual([
			{ type: 'http', username: 'web' },
			{ type: 'socks5' },
			{ type: 'socks4' },
			{ type: 'ssh' },
			{ type: 'ss', cipher: 'aes-256-gcm' }
		]);
	});

	test('a proxy rule needs at least one protocol; Shadowsocks needs a cipher and an effective password', () => {
		const none = emptyDraft();
		none.name = 'r';
		for (const entry of none.listen.protocols) entry.enabled = false;
		expect(errorsOf(none)).toEqual({ protocols: 'protocolRequired' });
		none.mode = 'forward';
		none.target.port = '5432';
		expect(errorsOf(none)).toEqual({});

		const ss = emptyDraft();
		ss.name = 'r';
		row(ss, 'ss').enabled = true;
		expect(errorsOf(ss)).toEqual({ ssPassword: 'passwordRequired' });
		row(ss, 'ss').cipher = '';
		expect(errorsOf(ss)).toEqual({ ssCipher: 'cipherRequired', ssPassword: 'passwordRequired' });
		ss.listen.password = 'placeholder';
		expect(errorsOf(ss)).toEqual({ ssCipher: 'cipherRequired' });
		row(ss, 'ss').cipher = 'aes-256-gcm';
		expect(errorsOf(ss)).toEqual({});
		// A custom row with an empty password still inherits the shared one.
		ss.listen.password = '';
		row(ss, 'ss').custom = true;
		expect(errorsOf(ss)).toEqual({ ssPassword: 'passwordRequired' });
		row(ss, 'ss').password = 'own';
		expect(errorsOf(ss)).toEqual({});
	});
});
