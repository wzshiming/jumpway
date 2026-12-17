<script lang="ts">
	import { onMount } from 'svelte';
	import { errorMessage } from '../lib/api';
	import ListBody from '../lib/components/stats/ListBody.svelte';
	import ListControls from '../lib/components/stats/ListControls.svelte';
	import StatsToolbar from '../lib/components/stats/StatsToolbar.svelte';
	import Banner from '../lib/components/ui/Banner.svelte';
	import Button from '../lib/components/ui/Button.svelte';
	import ErrorBanner from '../lib/components/ui/ErrorBanner.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import { expandedRows } from '../lib/expanded.svelte';
	import { retainFocus } from '../lib/focus.svelte';
	import {
		DEFAULT_HOST_SORT,
		HOST_SORT_KEYS,
		hostSortLabel,
		sortHosts,
		type HostSort
	} from '../lib/hosts';
	import { i18n, t } from '../lib/i18n.svelte';
	import { observedTargets } from '../lib/processes.svelte';
	import { stats } from '../lib/stats.svelte';
	import {
		aggregateTargetHosts,
		filterTargetHosts,
		TARGET_FILTERS,
		type TargetFilter
	} from '../lib/targets';
	import TargetHostItem from './targets/TargetHostItem.svelte';

	onMount(() => {
		const stopStats = stats.subscribe();
		const stopObserved = observedTargets.subscribe();
		return () => {
			stopStats();
			stopObserved();
		};
	});

	const hosts = $derived(aggregateTargetHosts(stats.data?.rules, observedTargets.data?.targets));
	let query = $state('');
	let filter = $state<TargetFilter>('');
	let sort = $state<HostSort>(DEFAULT_HOST_SORT);
	const filtering = $derived(filter !== '' || query.trim() !== '');
	const filtered = $derived(filterTargetHosts(hosts, query, i18n.language, filter));
	const shown = $derived(sortHosts(filtered, sort, i18n.language));
	retainFocus('[data-target-host-row]', () => shown);

	const expanded = expandedRows<string>();

	const FILTER_LABELS = {
		'': 'allTargetHosts',
		rules: 'targetsThroughRules',
		direct: 'targetsDirect'
	} as const;
</script>

<PageHeader
	title={t('page.targets')}
	description={t('desc.page.targets')}
	help={t('help.page.targets')}
>
	<StatsToolbar />
</PageHeader>

<section aria-label={t('targetHosts')} aria-busy={!stats.data && !stats.error}>
	{#if stats.error}
		<ErrorBanner error={stats.error} onretry={() => stats.refresh()} />
	{/if}
	{#if observedTargets.error}
		<Banner kind="warning" title={t('observedError')} message={errorMessage(observedTargets.error)}>
			<Button variant="secondary" onclick={() => void observedTargets.refresh()}
				>{t('retry')}</Button
			>
		</Banner>
	{/if}
	<ListControls bind:query bind:sort sortKeys={HOST_SORT_KEYS} labelFor={hostSortLabel}>
		{#snippet leading()}
			<select
				id="targets-filter"
				class="input w-auto max-w-[14rem]"
				aria-label={t('route')}
				bind:value={filter}
			>
				{#each TARGET_FILTERS as option (option)}
					<option value={option}>{t(FILTER_LABELS[option])}</option>
				{/each}
			</select>
		{/snippet}
		{#snippet trailing()}
			{#if filtering}
				<p class="text-sm text-fg-muted tabular-nums" data-host-count>
					{t('filteredHosts', { count: filtered.length, total: hosts.length })}
				</p>
			{/if}
		{/snippet}
	</ListControls>
	<ListBody
		items={stats.data ? shown : null}
		failed={!!stats.error}
		key={(host) => host.host}
		empty={t('noTargetHosts')}
		onclear={hosts.length
			? () => {
					query = '';
					filter = '';
				}
			: undefined}
	>
		{#snippet children(host)}
			<TargetHostItem {host} expanded={expanded.has(host.host)} ontoggle={expanded.toggle} />
		{/snippet}
	</ListBody>
</section>
