import type { MessageKey } from './i18n.svelte';
import type { ProcessRule, TPROXYExplanation, TPROXYRule } from './types';

// One condition of a rule: the sentence around its values ("To {list}") and the values, each
// shown on its own (an address, a network, a set or a port).
export interface RuleCondition {
	key: MessageKey;
	values: readonly string[];
}

// What a rule matches besides its network, one line per condition: its ports, destinations, sources
// and source ports.
export function ruleConditions(rule: ProcessRule): RuleCondition[] {
	const lines: RuleCondition[] = [];
	if (rule.ports?.length) lines.push({ key: 'explainPorts', values: rule.ports });
	if (rule.destinations?.length) lines.push({ key: 'explainTo', values: rule.destinations });
	if (rule.sources?.length) lines.push({ key: 'explainFrom', values: rule.sources });
	if (rule.source_ports?.length)
		lines.push({ key: 'explainSourcePorts', values: rule.source_ports });
	return lines;
}

// The address of a network: 10.0.0.0 of 10.0.0.0/8, the IP itself without a prefix length.
export function networkAddress(value: string): string {
	const slash = value.indexOf('/');
	return slash < 0 ? value : value.slice(0, slash);
}

// One rule of a TPROXY capture as both its steps take it: the packet filter's entries for it (one
// per action, each with its networks; none for a rule the filter cannot express, such as one by
// domain) and JumpWay's own reading of it (none for a filter entry JumpWay never sees).
export interface TPROXYRow {
	rule: string;
	system: TPROXYRule[];
	process: ProcessRule | null;
}

// Lines up the packet filter's rules with JumpWay's: both follow the configured order, the filter
// leaving out what it cannot express and splitting a rule whose networks act differently.
export function tproxyRows(system: readonly TPROXYRule[], process: readonly ProcessRule[]) {
	const rows: TPROXYRow[] = [];
	let next = 0;
	// The filter's entries from next on that read as text, consecutive.
	const take = (text: string) => {
		const group: TPROXYRule[] = [];
		while (next < system.length && system[next].rule.rule === text) group.push(system[next++]);
		return group;
	};
	const systemOnly = (end: number) => {
		while (next < end) {
			const text = system[next].rule.rule;
			rows.push({ rule: text, system: take(text), process: null });
		}
	};
	for (const rule of process) {
		const at = system.findIndex((entry, index) => index >= next && entry.rule.rule === rule.rule);
		if (at < 0) {
			rows.push({ rule: rule.rule, system: [], process: rule });
			continue;
		}
		systemOnly(at);
		rows.push({ rule: rule.rule, system: take(rule.rule), process: rule });
	}
	systemOnly(system.length);
	return rows;
}

// One table of the TPROXY rules: for the families JumpWay decides alike, with the filter rules
// installed for those families. process is false where JumpWay decides no rule: it takes no step.
export interface TPROXYGroup {
	families: string[];
	process: boolean;
	rows: TPROXYRow[];
}

// One table when JumpWay decides alike for every family, else one for each family it decides alike.
export function tproxyGroups(explanation: TPROXYExplanation): TPROXYGroup[] {
	const entries = explanation.process.length
		? explanation.process
		: [
				{
					families: explanation.families.map((family) => family.family),
					rules: { rules: [], sets: [] }
				}
			];
	return entries.map((entry) => {
		const system =
			entries.length > 1
				? explanation.rules.filter((rule) =>
						rule.families.some((family) => entry.families.includes(family))
					)
				: explanation.rules;
		return {
			families: entry.families,
			process: entry.rules.rules.length > 0,
			rows: tproxyRows(system, entry.rules.rules)
		};
	});
}

// How an action is shown: the packet filter redirects to JumpWay what JumpWay then captures.
export const RULE_ACTIONS: Record<
	ProcessRule['action'],
	{ tone: string; filter: MessageKey; jumpway: MessageKey }
> = {
	capture: {
		tone: 'bg-accent-soft text-accent',
		filter: 'explainAction.redirect',
		jumpway: 'explainAction.capture'
	},
	pass: {
		tone: 'bg-surface-2 text-fg-muted',
		filter: 'explainAction.pass',
		jumpway: 'explainAction.pass'
	},
	reject: {
		tone: 'bg-danger-soft text-danger',
		filter: 'explainAction.reject',
		jumpway: 'explainAction.reject'
	}
};

// The sets both steps name, by family: the filter's, then any only JumpWay's rules name.
export function tproxySets(explanation: TPROXYExplanation): TPROXYExplanation['sets'] {
	const sets = [...explanation.sets];
	for (const { rules } of explanation.process) {
		for (const set of rules.sets) {
			if (sets.some((known) => known.name === set.name)) continue;
			sets.push({
				name: set.name,
				ipv4: set.networks.filter((network) => !network.includes(':')),
				ipv6: set.networks.filter((network) => network.includes(':'))
			});
		}
	}
	return sets;
}
