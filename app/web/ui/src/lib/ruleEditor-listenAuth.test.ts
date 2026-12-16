import { describe, expect, test } from 'vitest';
import { LEGACY, row } from '../test/libHarness';
import { draftFrom, readRule, type DraftErrors } from './ruleEditor';
import type { Listen, Rule } from './types';

// The server's TestValidate table for listen credentials, translated to drafts the editor would
// send: `null` means the server accepts the rule.
describe('readRule mirrors validateListenAuth', () => {
	const proxy = (listen: Partial<Listen>): Rule => ({
		name: 'a',
		listen: { host: '127.0.0.1', port: 18200, ...listen },
		forward: {}
	});
	const ss = { type: 'ss', cipher: 'aes-256-gcm' };
	const cases: [string, Partial<Listen>, DraftErrors | null][] = [
		[
			'password_without_username',
			{ password: 'secret' },
			{ listenPassword: 'passwordNeedsUsername' }
		],
		[
			'username_with_colon',
			{ username: 'us:er', password: 'secret' },
			{ listenUsername: 'usernameColon' }
		],
		['username_and_password', { username: 'user', password: 'secret' }, null],
		['username_only', { username: 'user' }, null],
		['explicit_protocols', { port: 1080, protocols: [{ type: 'http' }, { type: 'socks5' }] }, null],
		['ss_only', { protocols: [{ ...ss, password: 'secret' }] }, null],
		['socks4_username_only', { protocols: [{ type: 'socks4', username: 'alice' }] }, null],
		[
			'protocol_username_with_colon',
			{ protocols: [{ type: 'http', username: 'a:b', password: 'secret' }] },
			{ protocolErrors: { http: { username: 'usernameColon' } } }
		],
		['ss_inherits_shared_password', { password: 'secret', protocols: [ss] }, null],
		[
			'shared_password_for_ss_beside_unauthenticated_http',
			{ password: 'secret', protocols: [...LEGACY, ss] },
			null
		],
		[
			'protocol_password_without_username',
			{ protocols: [{ type: 'http', password: 'secret' }] },
			{ protocolErrors: { http: { password: 'passwordNeedsUsername' } } }
		],
		[
			'protocol_password_without_username_beside_ss',
			{ password: 'shared', protocols: [ss, { type: 'socks5', password: 'secret' }] },
			{ protocolErrors: { socks5: { password: 'passwordNeedsUsername' } } }
		],
		[
			'shared_password_without_ss',
			{ password: 'secret', protocols: [{ type: 'http' }] },
			{ listenPassword: 'passwordNeedsUsername' }
		],
		[
			'shared_password_unused_by_ss',
			{ password: 'secret', protocols: [{ type: 'http' }, { ...ss, password: 'other' }] },
			{ listenPassword: 'passwordNeedsUsername' }
		],
		[
			'protocol_password_with_inherited_username',
			{ username: 'alice', protocols: [{ type: 'http', password: 'secret' }] },
			null
		],
		[
			'protocol_usernames_with_shared_password',
			{
				password: 'secret',
				protocols: [
					{ type: 'http', username: 'alice' },
					{ type: 'socks5', username: 'bob' }
				]
			},
			null
		],
		// SOCKS4 has no password field, so a stored password without a username lands on the username.
		[
			'socks4_password_without_username',
			{ protocols: [{ type: 'socks4', password: 'secret' }] },
			{ protocolErrors: { socks4: { username: 'passwordNeedsUsername' } } }
		],
		// The ss row has no username field to mark, so its stored ":" is left to the server's 400.
		[
			'ss_username_with_colon',
			{ protocols: [{ ...ss, username: 'a:b', password: 'secret' }] },
			null
		]
	];

	test.each(cases)('%s', (_, listen, expected) => {
		const result = readRule(draftFrom(proxy(listen)));
		expect(result.ok ? null : result.errors).toEqual(expected);
	});

	test('a stored ss username the form cannot show is neither refused nor altered', () => {
		const stored = proxy({ protocols: [{ ...ss, username: 'a:b', password: 'secret' }] });
		expect(readRule(draftFrom(stored))).toEqual({ ok: true, rule: stored });
	});

	test('the credential checks apply to proxy rules only and read the typed rows, not stored text', () => {
		const draft = draftFrom(proxy({ username: 'us:er', password: 'secret' }));
		draft.mode = 'forward';
		draft.target.port = '5432';
		expect(readRule(draft).ok).toBe(true);
		const typed = draftFrom(proxy({}));
		Object.assign(row(typed, 'http'), { custom: false, username: 'a:b', password: 'x' });
		expect(readRule(typed).ok).toBe(true);
		row(typed, 'http').custom = true;
		expect(readRule(typed)).toEqual({
			ok: false,
			errors: { protocolErrors: { http: { username: 'usernameColon' } } }
		});
	});
});
