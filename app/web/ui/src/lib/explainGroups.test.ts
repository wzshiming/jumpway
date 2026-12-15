import { expect, test } from 'vitest';
import { RULE_ACTIONS, tproxyGroups } from './explainRules';
import type { ProcessRule, TPROXYExplanation, TPROXYRule } from './types';

const process = (rule: string): ProcessRule => ({ rule, action: 'capture' });
const system = (rule: string, families: string[]): TPROXYRule => ({
	rule: process(rule),
	networks: ['tcp'],
	action: 'capture',
	port: 65001,
	families
});
const explanation = (
	rules: TPROXYRule[],
	process: TPROXYExplanation['process'],
	families = ['IPv4', 'IPv6']
): TPROXYExplanation => ({
	backend: 'nftables',
	sockets: [],
	rules,
	sets: [],
	process,
	families: families.map((family) => ({ family, system: [] }))
});
const shape = (groups: ReturnType<typeof tproxyGroups>) =>
	groups.map((group) => ({
		families: group.families,
		process: group.process,
		rows: group.rows.map((row) => [
			row.rule,
			row.system.map((entry) => entry.families.join('+')).join(' '),
			row.process ? 'jumpway' : '-'
		])
	}));

test('tproxyGroups makes one table of every family when JumpWay decides alike for all', () => {
	const both = ['IPv4', 'IPv6'];
	expect(
		shape(
			tproxyGroups(
				explanation(
					[system('reject:quic', ['IPv4']), system('tcp', both)],
					[{ families: both, rules: { rules: [process('tcp')], sets: [] } }]
				)
			)
		)
	).toEqual([
		{
			families: both,
			process: true,
			rows: [
				['reject:quic', 'IPv4', '-'],
				['tcp', 'IPv4+IPv6', 'jumpway']
			]
		}
	]);
});

test('tproxyGroups makes a table per family JumpWay decides apart, each with its filter rules', () => {
	expect(
		shape(
			tproxyGroups(
				explanation(
					[system('v4', ['IPv4']), system('tcp', ['IPv4', 'IPv6']), system('v6', ['IPv6'])],
					[
						{ families: ['IPv4'], rules: { rules: [process('v4'), process('tcp')], sets: [] } },
						{ families: ['IPv6'], rules: { rules: [], sets: [] } }
					]
				)
			)
		)
	).toEqual([
		{
			families: ['IPv4'],
			process: true,
			rows: [
				['v4', 'IPv4', 'jumpway'],
				['tcp', 'IPv4+IPv6', 'jumpway']
			]
		},
		{
			families: ['IPv6'],
			// JumpWay decides no rule of IPv6: the filter rules alone.
			process: false,
			rows: [
				['tcp', 'IPv4+IPv6', '-'],
				['v6', 'IPv6', '-']
			]
		}
	]);
});

test('tproxyGroups without JumpWay rules is one table of the families the filter is installed for', () => {
	expect(
		shape(tproxyGroups(explanation([system('tcp', ['IPv4'])], [], ['IPv4']))).map(
			({ families, process }) => ({ families, process })
		)
	).toEqual([{ families: ['IPv4'], process: false }]);
	expect(shape(tproxyGroups(explanation([], [])))).toEqual([
		{ families: ['IPv4', 'IPv6'], process: false, rows: [] }
	]);
});

test('RULE_ACTIONS shows capture as a redirect in the filter, the same tone in both steps', () => {
	expect(RULE_ACTIONS.capture.filter).toBe('explainAction.redirect');
	expect(RULE_ACTIONS.capture.jumpway).toBe('explainAction.capture');
	for (const action of ['pass', 'reject'] as const) {
		expect(RULE_ACTIONS[action].filter).toBe(RULE_ACTIONS[action].jumpway);
	}
});
