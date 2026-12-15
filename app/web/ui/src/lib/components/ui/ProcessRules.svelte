<script lang="ts">
	import { t, type MessageKey } from '../../i18n.svelte';
	import type { ProcessRule, ProcessRules } from '../../types';
	import MatchValue from '../inspect/MatchValue.svelte';
	import RuleRef from '../inspect/RuleRef.svelte';
	import NetworkBadge from '../stats/NetworkBadge.svelte';
	import RuleConditions from './RuleConditions.svelte';

	interface Props {
		process: ProcessRules;
		// What to say when JumpWay matches no rule at all.
		none: string;
		// Lists the sets the rules name with their networks; off where the page lists them already.
		// The set chips show their networks either way.
		listSets?: boolean;
	}

	let { process, none, listSets = true }: Props = $props();

	const ACTIONS: Record<ProcessRule['action'], { label: MessageKey; tone: string }> = {
		capture: { label: 'explainAction.capture', tone: 'bg-accent-soft text-accent' },
		pass: { label: 'explainAction.pass', tone: 'bg-surface-2 text-fg-muted' },
		reject: { label: 'explainAction.reject', tone: 'bg-danger-soft text-danger' }
	};

	const sets = $derived(new Map(process.sets.map((set) => [set.name, set.networks])));
</script>

<div data-explain-process>
	<h4 class="text-xs font-medium text-fg-muted">{t('explainProcess')}</h4>
	{#if process.rules.length}
		<p class="mt-0.5 text-xs text-fg-subtle">{t('explainProcessHint')}</p>
		<div class="mt-1 overflow-x-auto rounded-md border border-line">
			<table class="w-full min-w-[36rem] border-collapse text-left text-[12px]">
				<thead class="bg-surface-2 text-fg-muted">
					<tr>
						<th scope="col" class="w-8 px-2 py-1 font-medium">#</th>
						<th scope="col" class="px-2 py-1 font-medium">{t('explainColumnRule')}</th>
						<th scope="col" class="px-2 py-1 font-medium">{t('explainColumnAction')}</th>
						<th scope="col" class="px-2 py-1 font-medium">{t('explainColumnMatch')}</th>
					</tr>
				</thead>
				<tbody>
					{#each process.rules as rule, index (index)}
						<tr class="border-t border-line align-top" data-process-rule>
							<td class="px-2 py-1 text-fg-subtle tabular-nums">{index + 1}</td>
							<td class="px-2 py-1 font-mono whitespace-nowrap text-fg">{rule.rule}</td>
							<td class="px-2 py-1 whitespace-nowrap">
								<span class="rounded px-1.5 py-0.5 font-medium {ACTIONS[rule.action].tone}">
									{t(ACTIONS[rule.action].label)}
								</span>
								{#if rule.name}
									<span class="ml-1"><RuleRef name={rule.name} /></span>
								{/if}
							</td>
							<td class="px-2 py-1 text-fg">
								<!-- What it matches, a line per condition; a rule of no condition matches every flow. -->
								<div class="flex flex-wrap items-center gap-1" data-condition="network">
									{#if rule.network}<NetworkBadge network={rule.network} />{:else}{t(
											'explainAnyNetwork'
										)}{/if}
									{#if rule.protocol}<span class="text-fg-muted">· {rule.protocol}</span>{/if}
								</div>
								<RuleConditions {rule} {sets} />
								{#if rule.sniffs}
									<div class="text-warning">{t('explainSniffs')}</div>
								{/if}
							</td>
						</tr>
					{/each}
					<tr class="border-t border-line align-top text-fg-muted" data-process-rule="otherwise">
						<td class="px-2 py-1">–</td>
						<td class="px-2 py-1">{t('explainOtherwise')}</td>
						<td class="px-2 py-1 whitespace-nowrap">
							<span class="rounded px-1.5 py-0.5 font-medium {ACTIONS.pass.tone}">
								{t(ACTIONS.pass.label)}
							</span>
						</td>
						<td class="px-2 py-1">{t('explainOtherwiseMatch')}</td>
					</tr>
				</tbody>
			</table>
		</div>
		{#if listSets && process.sets.length}
			<h5 class="mt-2 text-xs font-medium text-fg-muted">{t('explainSets')}</h5>
			<dl class="mt-1 grid gap-1 text-[12px]" data-process-sets>
				{#each process.sets as set (set.name)}
					<div class="grid gap-x-2 sm:grid-cols-[8rem_1fr]">
						<dt class="font-mono text-fg">@{set.name}</dt>
						<dd class="break-words text-fg-muted">
							{#each set.networks as network, index (index)}{#if index > 0}{', '}{/if}<MatchValue
									value={network}
								/>{:else}{t('explainNoNetworks')}{/each}
						</dd>
					</div>
				{/each}
			</dl>
		{/if}
	{:else}
		<p class="mt-1 text-sm text-fg-muted">{none}</p>
	{/if}
</div>
