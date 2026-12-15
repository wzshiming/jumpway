<script lang="ts">
	import { onMount } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { errorMessage } from '../lib/api';
	import ListControls from '../lib/components/stats/ListControls.svelte';
	import EmptyState from '../lib/components/ui/EmptyState.svelte';
	import Banner from '../lib/components/ui/Banner.svelte';
	import Button from '../lib/components/ui/Button.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import SkeletonRows from '../lib/components/ui/SkeletonRows.svelte';
	import { retainFocus } from '../lib/focus.svelte';
	import { i18n, t } from '../lib/i18n.svelte';
	import {
		DEFAULT_PROCESS_SORT,
		PROCESS_FILTERS,
		PROCESS_SORT_KEYS,
		filterProcesses,
		processFilterLabel,
		processSortLabel,
		sortProcesses,
		type ProcessFilter,
		type ProcessSort
	} from '../lib/processes';
	import { processes } from '../lib/processes.svelte';
	import { list } from '../lib/types';
	import ProcessItem from './processes/ProcessItem.svelte';

	onMount(() => processes.subscribe());

	let filter = $state<ProcessFilter>('');
	let query = $state('');
	let sort = $state<ProcessSort>(DEFAULT_PROCESS_SORT);
	// Expanded PIDs; kept across polls.
	const expanded = new SvelteSet<number>();

	const all = $derived(list(processes.data?.processes));
	const filtered = $derived(filterProcesses(all, filter, query, i18n.language));
	const shown = $derived(sortProcesses(filtered, sort, i18n.language));
	const filtering = $derived(filter !== '' || query.trim() !== '');
	const unattributed = $derived(processes.data?.unattributed ?? 0);

	retainFocus('[data-process]', () => shown);

	function toggleRow(pid: number) {
		if (expanded.has(pid)) expanded.delete(pid);
		else expanded.add(pid);
	}
</script>

<PageHeader
	title={t('page.processes')}
	description={t('desc.page.processes')}
	help={t('help.page.processes')}
/>

<section aria-label={t('processes')} aria-busy={!processes.data && !processes.error}>
	{#if processes.error}
		<Banner kind="error" title={errorMessage(processes.error)} message={null}>
			<Button variant="secondary" onclick={() => void processes.refresh()}>{t('retry')}</Button>
		</Banner>
	{/if}
	{#if unattributed > 0}
		<Banner
			kind="info"
			title={t('unattributedTitle', { count: unattributed })}
			message={t('unattributedHint')}
		/>
	{/if}
	<ListControls bind:query bind:sort sortKeys={PROCESS_SORT_KEYS} labelFor={processSortLabel}>
		{#snippet leading()}
			<select
				id="processes-filter"
				class="input w-auto max-w-[14rem]"
				aria-label={t('route')}
				bind:value={filter}
			>
				{#each PROCESS_FILTERS as option (option)}
					<option value={option}>{processFilterLabel(option)}</option>
				{/each}
			</select>
		{/snippet}
		{#snippet trailing()}
			<p class="text-sm text-fg-muted tabular-nums" data-process-count>
				{filtering
					? t('filteredProcesses', { count: filtered.length, total: all.length })
					: t('processCount', { count: all.length })}
			</p>
		{/snippet}
	</ListControls>
	{#if !processes.data}
		{#if !processes.error}
			<SkeletonRows />
		{/if}
	{:else if shown.length === 0}
		<EmptyState
			message={t('noProcesses')}
			onclear={all.length
				? () => {
						query = '';
						filter = '';
					}
				: undefined}
		/>
	{:else}
		<div class="space-y-3">
			{#each shown as process (process.pid)}
				<ProcessItem {process} expanded={expanded.has(process.pid)} ontoggle={toggleRow} />
			{/each}
		</div>
	{/if}
</section>
