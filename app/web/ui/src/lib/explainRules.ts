import { t } from './i18n.svelte';
import type { ProcessRule } from './types';

// What a rule matches besides its network, one line per condition: its ports, destinations, sources
// and source ports.
export function ruleConditions(rule: ProcessRule): string[] {
	const lines: string[] = [];
	if (rule.ports?.length) lines.push(t('explainPorts', { list: rule.ports.join(', ') }));
	if (rule.destinations?.length) lines.push(t('explainTo', { list: rule.destinations.join(', ') }));
	if (rule.sources?.length) lines.push(t('explainFrom', { list: rule.sources.join(', ') }));
	if (rule.source_ports?.length)
		lines.push(t('explainSourcePorts', { list: rule.source_ports.join(', ') }));
	return lines;
}
