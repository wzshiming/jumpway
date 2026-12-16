<script lang="ts">
	import { onMount } from 'svelte';
	import ListControls from '../lib/components/stats/ListControls.svelte';
	import EmptyState from '../lib/components/ui/EmptyState.svelte';
	import StatsToolbar from '../lib/components/stats/StatsToolbar.svelte';
	import ErrorBanner from '../lib/components/ui/ErrorBanner.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import SkeletonRows from '../lib/components/ui/SkeletonRows.svelte';
	import { expandedRows } from '../lib/expanded.svelte';
	import { retainFocus } from '../lib/focus.svelte';
	import {
		DEFAULT_HOST_SORT,
		HOST_SORT_KEYS,
		aggregateHosts,
		filterHosts,
		hostSortLabel,
		sortHosts,
		type HostSort
	} from '../lib/hosts';
	import { i18n, t } from '../lib/i18n.svelte';
	import { stats } from '../lib/stats.svelte';
	import HostItem from './hosts/HostItem.svelte';

	onMount(() => stats.subscribe());

	const hosts = $derived(aggregateHosts(stats.data?.rules));
	let query = $state('');
	let sort = $state<HostSort>(DEFAULT_HOST_SORT);
	const filtering = $derived(query.trim() !== '');
	const filtered = $derived(filterHosts(hosts, query, i18n.language));
	const shown = $derived(sortHosts(filtered, sort, i18n.language));
	retainFocus('[data-host]', () => shown);

	const expanded = expandedRows<string>();
</script>

<PageHeader title={t('page.hosts')} description={t('desc.page.hosts')} help={t('help.page.hosts')}>
	<StatsToolbar />
</PageHeader>

<section aria-label={t('hosts')} aria-busy={!stats.data && !stats.error}>
	{#if stats.error}
		<ErrorBanner error={stats.error} onretry={() => stats.refresh()} />
	{/if}
	<ListControls bind:query bind:sort sortKeys={HOST_SORT_KEYS} labelFor={hostSortLabel}>
		{#snippet trailing()}
			{#if filtering}
				<p class="text-sm text-fg-muted tabular-nums" data-host-count>
					{t('filteredHosts', { count: filtered.length, total: hosts.length })}
				</p>
			{/if}
		{/snippet}
	</ListControls>
	{#if !stats.data}
		{#if !stats.error}
			<SkeletonRows />
		{/if}
	{:else if shown.length === 0}
		<EmptyState message={t('noHosts')} onclear={hosts.length ? () => (query = '') : undefined} />
	{:else}
		<div class="space-y-3">
			{#each shown as host (host.host)}
				<HostItem {host} expanded={expanded.has(host.host)} ontoggle={expanded.toggle} />
			{/each}
		</div>
	{/if}
</section>
