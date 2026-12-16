import type { Rule } from '../../src/lib/types.ts';

// What GET /apis/configs/rules answers, plus rule sets kept apart for the tests that need them.

export const rulesFixture: Rule[] = [
	{
		name: 'office',
		listen: { host: '127.0.0.1', port: 18097 },
		forward: {
			way: [
				'socks5://demo:placeholder@hop-a.example:1080',
				{ lb: ['ssh://ops@bastion.example:22', 'ssh://ops@bastion-2.example:22'] }
			]
		}
	},
	{
		name: 'mirror',
		listen: { host: '127.0.0.1', port: 18098 },
		forward: { host: '10.0.0.5', port: 5432, way: ['ssh://ops@bastion.example:22'] }
	},
	{
		name: 'db-tunnel',
		listen: { host: '0.0.0.0', port: 18099, way: ['ssh://ops@edge.example:22'] },
		forward: { host: '127.0.0.1', port: 5432 }
	},
	{
		name: 'lab',
		disabled: true,
		listen: { host: '127.0.0.1', port: 18100, username: 'demo', password: 'placeholder' },
		forward: {}
	}
];

// Virtual endpoints, kept apart so the four-rule counts above stay valid: many entries share
// one exit channel; orphan forwards to a channel nobody listens on (allowed, dangling).
export const virtualRulesFixture: Rule[] = [
	{ name: 'shared-exit', listen: { host: '', port: 0, virtual: 'exit' }, forward: {} },
	{ name: 'lan-entry', listen: { host: '0.0.0.0', port: 18101 }, forward: { virtual: 'exit' } },
	{ name: 'orphan', listen: { host: '127.0.0.1', port: 18102 }, forward: { virtual: 'missing' } }
];

export const protocolRulesFixture: Rule[] = [
	{
		name: 'ss-only',
		listen: {
			host: '0.0.0.0',
			port: 18200,
			protocols: [{ type: 'ss', password: 'placeholder', cipher: 'chacha20-ietf-poly1305' }]
		},
		forward: {}
	},
	{
		name: 'mixed',
		listen: {
			host: '127.0.0.1',
			port: 18201,
			username: 'demo',
			password: 'placeholder',
			protocols: [
				{ type: 'http' },
				{ type: 'socks5', username: 'socks-user', password: 'socks-pass' }
			]
		},
		forward: {}
	}
];
