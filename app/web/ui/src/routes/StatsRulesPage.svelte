<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { SvelteMap } from 'svelte/reactivity';
	import ListControls from '../lib/components/stats/ListControls.svelte';
	import EmptyState from '../lib/components/ui/EmptyState.svelte';
	import StatsToolbar from '../lib/components/stats/StatsToolbar.svelte';
	import ErrorBanner from '../lib/components/ui/ErrorBanner.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import SkeletonRows from '../lib/components/ui/SkeletonRows.svelte';
	import { expandedRows } from '../lib/expanded.svelte';
	import { retainFocus } from '../lib/focus.svelte';
	import { i18n, t } from '../lib/i18n.svelte';
	import { router } from '../lib/router.svelte';
	import { forwardTarget, listenAddress } from '../lib/rule';
	import { RuleList } from '../lib/ruleList.svelte';
	import { stats } from '../lib/stats.svelte';
	import {
		DEFAULT_RULE_SORT,
		RULE_SORT_KEYS,
		buildRows,
		filterRows,
		ruleSortLabel,
		sortRows,
		type RuleSort,
		type StatsRow
	} from '../lib/statsRows';
	import { status } from '../lib/status.svelte';
	import { list } from '../lib/types';
	import RuleItem from './stats/RuleItem.svelte';

	const ruleList = new RuleList();

	onMount(() => {
		ruleList.load();
		const unsubscribe = stats.subscribe();
		return () => {
			ruleList.abort();
			unsubscribe();
		};
	});

	const rules = $derived(ruleList.rules);
	const runtimeRules = $derived(list(status.data?.rules));
	const snapshotRules = $derived(list(stats.data?.rules));
	const rows = $derived(buildRows(rules, runtimeRules, snapshotRules));
	const ready = $derived(rules !== null || stats.data !== null);

	let query = $state('');
	let sort = $state<RuleSort>(DEFAULT_RULE_SORT);
	const filtering = $derived(query.trim() !== '');

	const addressOf = (row: StatsRow) =>
		row.runtime?.address ?? (row.rule ? listenAddress(row.rule) : '');
	const targetOf = (row: StatsRow) =>
		row.runtime?.target ?? (row.rule ? forwardTarget(row.rule) : '');

	const filtered = $derived(filterRows(rows, query, i18n.language, addressOf, targetOf));
	const shown = $derived(sortRows(filtered, sort, i18n.language));
	retainFocus('[data-rule]', () => shown);

	const expanded = expandedRows<string>();
	// A Map: a rule named "toString" or "__proto__" must not resolve to an Object.prototype member.
	const toggles = new SvelteMap<string, HTMLButtonElement>();
	// The rule named by ?rule= is expanded and focused once its row exists.
	let focusPending = $state<string | null>(null);
	const route = $derived(router.route);

	$effect(() => {
		const name = route.rule;
		if (!name) return;
		untrack(() => {
			expanded.open(name);
			focusPending = name;
		});
	});
	$effect(() => {
		const name = focusPending;
		const toggle = name === null ? undefined : toggles.get(name);
		if (!toggle) return;
		focusPending = null;
		toggle.focus();
		toggle.scrollIntoView?.({ block: 'center' });
	});
</script>

<PageHeader title={t('page.stats')} description={t('desc.page.stats')} help={t('help.page.stats')}>
	<StatsToolbar />
</PageHeader>

<section aria-label={t('stats')} aria-busy={ruleList.loading}>
	{#if ruleList.error}
		<ErrorBanner error={ruleList.error} onretry={ruleList.load} />
	{/if}
	{#if stats.error}
		<ErrorBanner error={stats.error} onretry={() => stats.refresh()} />
	{/if}
	<ListControls bind:query bind:sort sortKeys={RULE_SORT_KEYS} labelFor={ruleSortLabel}>
		{#snippet trailing()}
			{#if filtering}
				<p class="text-sm text-fg-muted tabular-nums" data-rule-count>
					{t('filteredRules', { count: filtered.length, total: rows.length })}
				</p>
			{/if}
		{/snippet}
	</ListControls>
	{#if !ready}
		{#if !ruleList.error && !stats.error}
			<SkeletonRows />
		{/if}
	{:else if shown.length === 0}
		<EmptyState message={t('noRules')} onclear={rows.length ? () => (query = '') : undefined} />
	{:else}
		<div class="space-y-3">
			{#each shown as row (row.name)}
				<RuleItem
					{row}
					{rules}
					address={addressOf(row)}
					target={targetOf(row)}
					expanded={expanded.has(row.name)}
					ontoggle={expanded.toggle}
					bind:toggle={
						() => toggles.get(row.name) ?? null,
						(node) => (node ? toggles.set(row.name, node) : toggles.delete(row.name))
					}
				/>
			{/each}
		</div>
	{/if}
</section>
