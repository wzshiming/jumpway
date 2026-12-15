import { describe, expect, test } from 'vitest';
import {
	chainSummary,
	EXIT_ROLES,
	forwardTarget,
	hopTitle,
	hostPort,
	isForward,
	LISTEN_ROLES,
	listenAddress,
	hopHost,
	routeSummary,
	stageTitle,
	virtualChannels,
	virtualPeers
} from './rule';
import type { Rule } from './types';

const rule = (forward: Rule['forward'], listen: Partial<Rule['listen']> = {}): Rule => ({
	name: 'r',
	listen: { host: '127.0.0.1', port: 1080, ...listen },
	forward
});

describe('rule helpers', () => {
	test('a forward port above zero means port-forward mode; zero or absent means proxy mode', () => {
		expect(isForward(rule({ host: '10.0.0.5', port: 5432 }))).toBe(true);
		expect(isForward(rule({ host: '10.0.0.5', port: 0 }))).toBe(false);
		expect(isForward(rule({}))).toBe(false);
	});

	test('hostPort brackets bare IPv6 hosts and keeps everything else verbatim', () => {
		expect(hostPort('127.0.0.1', 1080)).toBe('127.0.0.1:1080');
		expect(hostPort('::1', 1080)).toBe('[::1]:1080');
		expect(hostPort('[::1]', 1080)).toBe('[::1]:1080');
	});

	// config.Address.String(): an empty host means 127.0.0.1.
	test('an empty or missing host is the loopback address, as the backend binds it', () => {
		expect(hostPort('', 18099)).toBe('127.0.0.1:18099');
		expect(hostPort(undefined, 5432)).toBe('127.0.0.1:5432');
		expect(hostPort('', 0)).toBe('127.0.0.1:0');
		expect(hostPort(undefined, undefined)).toBe('127.0.0.1:0');
		expect(listenAddress(rule({}, { host: '', port: 18099 }))).toBe('127.0.0.1:18099');
		expect(forwardTarget(rule({ port: 5432 }))).toBe('127.0.0.1:5432');
		expect(forwardTarget(rule({ host: '', port: 5432 }))).toBe('127.0.0.1:5432');
	});

	test('forwardTarget is empty for proxy rules and host:port for forward rules', () => {
		expect(forwardTarget(rule({}))).toBe('');
		expect(forwardTarget(rule({ host: '', port: 0 }))).toBe('');
		expect(forwardTarget(rule({ host: 'fd00::5', port: 5432 }))).toBe('[fd00::5]:5432');
	});

	test('listenAddress joins the configured listen host and port', () => {
		expect(listenAddress(rule({}, { host: '0.0.0.0', port: 18099 }))).toBe('0.0.0.0:18099');
	});
});

describe('virtual endpoints', () => {
	test('a virtual forward is port-forward mode and formats as virtual://channel', () => {
		const virtual = rule({ virtual: 'exit' });
		expect(isForward(virtual)).toBe(true);
		expect(forwardTarget(virtual)).toBe('virtual://exit');
	});

	test('a virtual listen formats as virtual://channel instead of host:port', () => {
		expect(listenAddress(rule({}, { host: '', port: 0, virtual: 'exit' }))).toBe('virtual://exit');
	});
});

describe('virtual peers', () => {
	const rules: Rule[] = [
		{ name: 'shared-exit', listen: { host: '', port: 0, virtual: 'exit' }, forward: {} },
		{ name: 'lan-entry', listen: { host: '0.0.0.0', port: 18100 }, forward: { virtual: 'exit' } },
		{
			name: 'wifi-entry',
			listen: { host: '127.0.0.1', port: 18101 },
			forward: { virtual: 'exit' }
		},
		{
			name: 'off',
			disabled: true,
			listen: { host: '127.0.0.1', port: 18102 },
			forward: { virtual: 'exit' }
		},
		{ name: 'orphan', listen: { host: '127.0.0.1', port: 18103 }, forward: { virtual: 'missing' } }
	];
	const names = (peers: Rule[]) => peers.map((peer) => peer.name);

	test('a listen channel is fed by every enabled rule forwarding to it, matched by channel not name', () => {
		expect(names(virtualPeers(rules, 'listen', 'exit', 'shared-exit'))).toEqual([
			'lan-entry',
			'wifi-entry'
		]);
	});

	test('a target channel resolves to its enabled listener; a dangling channel has none', () => {
		expect(names(virtualPeers(rules, 'forward', 'exit', 'lan-entry'))).toEqual(['shared-exit']);
		expect(virtualPeers(rules, 'forward', 'missing', 'orphan')).toEqual([]);
		expect(virtualPeers(rules, 'forward', '', 'orphan')).toEqual([]);
	});

	test('self is excluded by its saved name, so a renamed draft never sees its stale copy', () => {
		expect(names(virtualPeers(rules, 'listen', 'exit', 'lan-entry'))).toEqual(['wifi-entry']);
	});

	test('channel suggestions are the counterpart channels of other rules, deduplicated', () => {
		expect(virtualChannels(rules, 'listen', 'shared-exit')).toEqual(['exit', 'missing']);
		expect(virtualChannels(rules, 'forward', 'lan-entry')).toEqual(['exit']);
		expect(virtualChannels(rules, 'forward', 'shared-exit')).toEqual([]);
	});
});

// Hop 1 is the exit end; the last hop is dialed from this machine (legacy chainSummary/hopStage).
describe('chain labels', () => {
	test('chainSummary walks from this machine through the hops in reverse to the target', () => {
		expect(chainSummary(0)).toBe('direct');
		expect(chainSummary(0, '10.0.0.5:5432')).toBe('this machine \u2192 10.0.0.5:5432');
		expect(chainSummary(2)).toBe('this machine \u2192 Hop 2 \u2192 Hop 1 \u2192 target');
		expect(chainSummary(1, '[fd00::5]:5432')).toBe(
			'this machine \u2192 Hop 1 \u2192 [fd00::5]:5432'
		);
	});

	test('hopTitle names the first and last roles, both for a single hop', () => {
		expect(hopTitle(0, 1, EXIT_ROLES)).toBe(
			'Hop 1 \u00b7 exit node \u00b7 dialed from this machine'
		);
		expect(hopTitle(0, 3, EXIT_ROLES)).toBe('Hop 1 \u00b7 exit node');
		expect(hopTitle(1, 3, EXIT_ROLES)).toBe('Hop 2');
		expect(hopTitle(2, 3, EXIT_ROLES)).toBe('Hop 3 \u00b7 dialed from this machine');
		expect(hopTitle(0, 2, LISTEN_ROLES)).toBe('Hop 1 \u00b7 binds the port');
		expect(hopTitle(1, 2, LISTEN_ROLES)).toBe('Hop 2 \u00b7 dialed from this machine');
	});

	test('stageTitle adds the entry role to a multi-hop exit chain only', () => {
		expect(stageTitle(1, 2, 'forward')).toBe(
			'Hop 2 \u00b7 entry node \u00b7 dialed from this machine'
		);
		expect(stageTitle(0, 2, 'forward')).toBe('Hop 1 \u00b7 exit node');
		expect(stageTitle(0, 1, 'forward')).toBe(
			'Hop 1 \u00b7 exit node \u00b7 dialed from this machine'
		);
		expect(stageTitle(1, 2, 'listen')).toBe('Hop 2 \u00b7 dialed from this machine');
		expect(stageTitle(0, 1, 'listen')).toBe(
			'Hop 1 \u00b7 binds the port \u00b7 dialed from this machine'
		);
	});
});

describe('routeSummary', () => {
	test('a local proxy entry with no chains goes straight to the target its clients pick', () => {
		expect(routeSummary(rule({}))).toEqual({
			entry: 'local',
			exit: 'proxy',
			listenHops: [],
			exitHops: []
		});
	});

	test('both chains read in the order a connection passes them; load-balanced hops count their spares', () => {
		const route = routeSummary(
			rule(
				{
					host: '10.0.0.5',
					port: 22,
					way: ['socks5://u:p@exit.example:1080', { lb: ['ssh://a.example', 'ssh://b.example'] }]
				},
				{ way: ['ssh://ops@edge.example:22', 'nc: inner 22'] }
			)
		);
		expect(route.entry).toBe('remote');
		expect(route.exit).toBe('target');
		expect(route.listenHops.map((hop) => [hopHost(hop.urls[0]), hop.title])).toEqual([
			['edge.example', 'Hop 1 \u00b7 binds the port'],
			['nc: inner 22', 'Hop 2 \u00b7 dialed from this machine']
		]);
		// The hop dialed first leads; the exit node next to the target closes the chain.
		expect(route.exitHops.map((hop) => [hopHost(hop.urls[0]), hop.title, hop.urls])).toEqual([
			[
				'a.example',
				'Hop 2 \u00b7 entry node \u00b7 dialed from this machine',
				['ssh://a.example', 'ssh://b.example']
			],
			['exit.example', 'Hop 1 \u00b7 exit node', ['socks5://u:p@exit.example:1080']]
		]);
	});

	test('virtual channels are entries and exits of their own', () => {
		expect(
			routeSummary(rule({ virtual: 'exit' }, { host: '', port: 0, virtual: 'in' }))
		).toMatchObject({
			entry: 'virtual',
			exit: 'virtual'
		});
	});

	test('hopHost keeps only the host of a URL and the display form of anything else', () => {
		expect(hopHost('ssh://ops:secret@[::1]:22')).toBe('::1');
		expect(hopHost('cmd:ssh -W %h:%p jump')).toBe('cmd:ssh -W %h:%p jump');
	});
});
