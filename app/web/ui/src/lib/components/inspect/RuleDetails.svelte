<script lang="ts">
	import { onMount } from 'svelte';
	import { formatBytes, formatCount, redactCredentials } from '../../format';
	import { t } from '../../i18n.svelte';
	import { RuleList } from '../../ruleList.svelte';
	import { ruleRoute, statsRoute } from '../../routes';
	import { statsSummary } from '../../stats.svelte';
	import { ruleChip, status } from '../../status.svelte';
	import Address from './Address.svelte';
	import StatusChip from '../ui/StatusChip.svelte';

	// What a rule is doing now: its state, where it listens and forwards, and its traffic.
	interface Props {
		name: string;
	}

	let { name }: Props = $props();

	// The configuration says whether the rule is disabled, which the runtime does not list.
	const configured = new RuleList();

	// Fresh traffic while the card is open.
	onMount(() => {
		configured.load();
		const unsubscribe = statsSummary.subscribe();
		return () => {
			configured.abort();
			unsubscribe();
		};
	});

	const rule = $derived(configured.rules?.find((rule) => rule.name === name) ?? null);
	const runtime = $derived(status.data?.rules?.find((rule) => rule.name === name) ?? null);
	const traffic = $derived(
		statsSummary.data?.rules?.find((rule) => rule.name === name)?.stats ?? null
	);
	const chip = $derived(ruleChip(rule ?? {}, runtime));
</script>

<header class="pr-7">
	<p class="text-xs text-fg-subtle">{t('inspect.rule')}</p>
	<p class="mt-0.5 font-semibold [overflow-wrap:anywhere]" data-inspect-value>{name}</p>
</header>

<dl class="mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1.5">
	<dt class="text-fg-subtle">{t('inspect.state')}</dt>
	<dd class="min-w-0"><StatusChip state={chip.state} label={chip.label} /></dd>
	{#if runtime?.address}
		<dt class="text-fg-subtle">{t('inspect.listen')}</dt>
		<dd class="min-w-0" data-inspect-listen>
			<Address address={runtime.address} interactive={false} />
		</dd>
	{/if}
	{#if runtime?.target}
		<dt class="text-fg-subtle">{t('inspect.target')}</dt>
		<dd class="min-w-0" data-inspect-target>
			<Address address={runtime.target} interactive={false} />
		</dd>
	{/if}
	{#if traffic}
		<dt class="text-fg-subtle">{t('inspect.traffic')}</dt>
		<dd class="min-w-0 tabular-nums" data-inspect-traffic>
			↑ {formatBytes(traffic.up)} · ↓ {formatBytes(traffic.down)}
		</dd>
		<dt class="text-fg-subtle">{t('inspect.active')}</dt>
		<dd class="min-w-0 tabular-nums" data-inspect-active>{formatCount(traffic.active)}</dd>
	{/if}
	{#if runtime?.error}
		<dt class="text-fg-subtle">{t('inspect.error')}</dt>
		<dd class="min-w-0 [overflow-wrap:anywhere] text-danger">
			{redactCredentials(runtime.error)}
		</dd>
	{/if}
</dl>
{#if status.data && !runtime && !rule?.disabled}
	<p class="mt-2 text-fg-muted" data-inspect-missing>{t('inspect.ruleMissing')}</p>
{/if}

<nav class="mt-3 flex flex-wrap gap-x-3 gap-y-1 border-t border-line pt-2 text-xs">
	<a href={ruleRoute(name)} class="text-accent hover:underline">{t('inspect.editRule')}</a>
	<a href={statsRoute('stats', name)} class="text-accent hover:underline"
		>{t('inspect.viewTraffic')}</a
	>
	<a href={statsRoute('connections', name)} class="text-accent hover:underline"
		>{t('inspect.viewConnections')}</a
	>
</nav>
