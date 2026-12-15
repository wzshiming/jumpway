<script lang="ts">
	import { ruleConditions } from '../../explainRules';
	import { around } from '../../i18n.svelte';
	import type { ProcessRule } from '../../types';
	import MatchValue from '../inspect/MatchValue.svelte';

	// What a rule matches besides its network, a line per condition, each value in its own form.
	interface Props {
		rule: ProcessRule;
		sets?: ReadonlyMap<string, readonly string[]>;
	}

	let { rule, sets }: Props = $props();
</script>

{#each ruleConditions(rule) as line (line.key)}
	{@const [before, after] = around(line.key, 'list')}
	<div class="[overflow-wrap:anywhere]" data-condition={line.key}>
		{before}{#each line.values as value, index (index)}{#if index > 0}{', '}{/if}<MatchValue
				{value}
				{sets}
			/>{/each}{after}
	</div>
{/each}
