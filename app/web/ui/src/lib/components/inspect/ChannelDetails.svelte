<script lang="ts">
	import { onMount } from 'svelte';
	import IconTriangleAlert from '~icons/lucide/triangle-alert';
	import { configsApi } from '../../api';
	import { t } from '../../i18n.svelte';
	import { list } from '../../list';
	import type { Rule } from '../../types';
	import CopyButton from './CopyButton.svelte';
	import RuleRef from './RuleRef.svelte';

	// A virtual channel: the rules that send connections into it and the rule that takes them out.
	interface Props {
		name: string;
	}

	let { name }: Props = $props();
	let rules = $state.raw<Rule[] | null>(null);
	let failed = $state(false);

	onMount(() => {
		const controller = new AbortController();
		configsApi.listRules(controller.signal).then(
			(answer) => (rules = list(answer)),
			() => {
				if (!controller.signal.aborted) failed = true;
			}
		);
		return () => controller.abort();
	});

	const value = $derived('virtual://' + name);
	// Entries forward into the channel; the exit listens on it.
	const entries = $derived((rules ?? []).filter((rule) => rule.forward.virtual?.trim() === name));
	const exits = $derived((rules ?? []).filter((rule) => rule.listen.virtual?.trim() === name));
	const enabledExit = $derived(exits.some((rule) => !rule.disabled));
</script>

{#snippet ruleList(items: Rule[], key: string)}
	{#if items.length}
		<ul class="flex flex-wrap gap-1" data-inspect-channel={key}>
			{#each items as rule (rule.name)}
				<li class="inline-flex items-center gap-1">
					<RuleRef name={rule.name} interactive={false} />
					{#if rule.disabled}<span class="text-xs text-fg-subtle">{t('disabled')}</span>{/if}
				</li>
			{/each}
		</ul>
	{:else}
		<span class="text-fg-muted" data-inspect-channel={key}>{t('inspect.noRules')}</span>
	{/if}
{/snippet}

<header class="pr-7">
	<p class="text-xs text-fg-subtle">{t('inspect.channel')}</p>
	<div class="mt-0.5 flex items-start gap-1">
		<p class="min-w-0 pt-0.5 font-mono font-semibold [overflow-wrap:anywhere]" data-inspect-value>
			{value}
		</p>
		<CopyButton {value} />
	</div>
</header>

{#if failed}
	<p class="mt-2 text-fg-muted">{t('inspect.rulesFailed')}</p>
{:else if !rules}
	<p class="mt-2 text-fg-muted">{t('inspect.pending')}</p>
{:else}
	<dl class="mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1.5">
		<dt class="text-fg-subtle">{t('virtualIncoming')}</dt>
		<dd class="min-w-0">{@render ruleList(entries, 'entries')}</dd>
		<dt class="text-fg-subtle">{t('virtualOutgoing')}</dt>
		<dd class="min-w-0">{@render ruleList(exits, 'exits')}</dd>
	</dl>
	{#if !enabledExit}
		<p class="mt-2 flex items-start gap-1.5 text-warning" data-inspect-status="no-listener">
			<IconTriangleAlert class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
			{t('virtualNoListener')}
		</p>
	{/if}
{/if}
