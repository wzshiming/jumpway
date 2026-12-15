import { expect, test } from 'vitest';
import { tproxyRows, tproxySets } from './explainRules';
import type { ProcessRule, TPROXYExplanation, TPROXYRule } from './types';

const process = (rule: string): ProcessRule => ({ rule, action: 'pass' });
const system = (rule: string, networks: ('tcp' | 'udp')[], port?: number): TPROXYRule => ({
	rule: process(rule),
	networks,
	action: port ? 'capture' : 'pass',
	port,
	families: ['IPv4', 'IPv6']
});
const shape = (rows: ReturnType<typeof tproxyRows>) =>
	rows.map((row) => [
		row.rule,
		row.system.map((entry) => entry.networks.join('+')).join(' '),
		row.process ? 'jumpway' : '-'
	]);

test('tproxyRows lines the packet filter up with JumpWay, one row a rule', () => {
	expect(
		shape(
			tproxyRows(
				[
					system('udp->53', ['udp'], 65003),
					system('pass->@reserved', ['tcp', 'udp']),
					// One rule whose networks go to different sockets: two entries, one row.
					system('tcp', ['tcp'], 65001),
					system('tcp', ['udp'], 65002)
				],
				[
					process('udp->53'),
					process('pass->@reserved'),
					process('pass:tls->*.example'),
					process('tcp')
				]
			)
		)
	).toEqual([
		['udp->53', 'udp', 'jumpway'],
		['pass->@reserved', 'tcp+udp', 'jumpway'],
		// Matched by domain: the filter cannot express it.
		['pass:tls->*.example', '', 'jumpway'],
		['tcp', 'tcp udp', 'jumpway']
	]);
});

test('tproxyRows keeps the filter entries JumpWay never reads, in their place', () => {
	expect(
		shape(
			tproxyRows(
				[
					system('reject:quic', ['udp'], 65002),
					system('tcp', ['tcp'], 65001),
					system('udp', ['udp'], 65002)
				],
				[process('tcp')]
			)
		)
	).toEqual([
		['reject:quic', 'udp', '-'],
		['tcp', 'tcp', 'jumpway'],
		['udp', 'udp', '-']
	]);
	expect(shape(tproxyRows([], []))).toEqual([]);
});

test('tproxySets lists the sets once, adding those only JumpWay names split by family', () => {
	const explanation = {
		sets: [{ name: 'office', ipv4: ['10.0.0.0/8'], ipv6: [] }],
		process: [
			{
				families: ['IPv4', 'IPv6'],
				rules: {
					rules: [],
					sets: [
						{ name: 'office', networks: ['10.0.0.0/8'] },
						{ name: 'lab', networks: ['192.0.2.0/24', 'fd00::/8'] }
					]
				}
			}
		]
	} as unknown as TPROXYExplanation;
	expect(tproxySets(explanation)).toEqual([
		{ name: 'office', ipv4: ['10.0.0.0/8'], ipv6: [] },
		{ name: 'lab', ipv4: ['192.0.2.0/24'], ipv6: ['fd00::/8'] }
	]);
});
