<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { SvelteMap, SvelteSet } from 'svelte/reactivity';
	import { configsApi, errorMessage, isAborted } from '../lib/api';
	import ChainFlow, { type HopStage } from '../lib/components/rules/ChainFlow.svelte';
	import VirtualPeers from '../lib/components/rules/VirtualPeers.svelte';
	import Disclosure from '../lib/components/stats/Disclosure.svelte';
	import HopDetail from '../lib/components/stats/HopDetail.svelte';
	import ListControls from '../lib/components/stats/ListControls.svelte';
	import RuleTargets from '../lib/components/stats/RuleTargets.svelte';
	import EmptyState from '../lib/components/ui/EmptyState.svelte';
	import StatsToolbar from '../lib/components/stats/StatsToolbar.svelte';
	import TrafficDetail from '../lib/components/stats/TrafficDetail.svelte';
	import Banner from '../lib/components/ui/Banner.svelte';
	import Button from '../lib/components/ui/Button.svelte';
	import Address from '../lib/components/inspect/Address.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import SkeletonRows from '../lib/components/ui/SkeletonRows.svelte';
	import StatusChip from '../lib/components/ui/StatusChip.svelte';
	import { retainFocus } from '../lib/focus.svelte';
	import { DASH } from '../lib/format';
	import { i18n, t } from '../lib/i18n.svelte';
	import { router } from '../lib/router.svelte';
	import { statsRoute } from '../lib/routes';
	import { forwardTarget, isForward, listenAddress } from '../lib/rule';
	import { stats } from '../lib/stats.svelte';
	import {
		DEFAULT_RULE_SORT,
		RULE_SORT_KEYS,
		buildRows,
		filterRows,
		ruleSortLabel,
		sortRows,
		statsChip,
		statsWayOf,
		type RuleSort,
		type StatsRow
	} from '../lib/statsRows';
	import { status } from '../lib/status.svelte';
	import { trend } from '../lib/trend.svelte';
	import { list, type Rule } from '../lib/types';
	import { normalizeWay } from '../lib/way';

	let rules = $state.raw<Rule[] | null>(null);
	let error = $state.raw<unknown>(null);
	let loading = $state(false);
	let controller: AbortController | null = null;

	function load() {
		controller?.abort();
		const own = new AbortController();
		controller = own;
		loading = true;
		error = null;
		configsApi
			.listRules(own.signal)
			.then(
				(value) => {
					if (controller === own) rules = list(value);
				},
				(reason: unknown) => {
					if (controller === own && !isAborted(reason)) error = reason;
				}
			)
			.finally(() => {
				if (controller !== own) return;
				controller = null;
				loading = false;
			});
	}

	onMount(() => {
		load();
		const unsubscribe = stats.subscribe();
		return () => {
			controller?.abort();
			controller = null;
			unsubscribe();
		};
	});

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
	const remoteOf = (row: StatsRow) =>
		row.runtime?.remote ?? (row.rule ? normalizeWay(row.rule.listen.way).length > 0 : false);

	const filtered = $derived(filterRows(rows, query, i18n.language, addressOf, targetOf));
	const shown = $derived(sortRows(filtered, sort, i18n.language));
	retainFocus('[data-rule]', () => shown);

	const expanded = new SvelteSet<string>();
	// A Map: a rule named "toString" or "__proto__" must not resolve to an Object.prototype member.
	const toggles = new SvelteMap<string, HTMLButtonElement>();
	// The rule named by ?rule= is expanded and focused once its row exists.
	let focusPending = $state<string | null>(null);
	const route = $derived(router.route);

	$effect(() => {
		const name = route.rule;
		if (!name) return;
		untrack(() => {
			expanded.add(name);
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

	function toggleRow(name: string) {
		if (expanded.has(name)) expanded.delete(name);
		else expanded.add(name);
	}
</script>

<PageHeader title={t('page.stats')} description={t('desc.page.stats')} help={t('help.page.stats')}>
	<StatsToolbar />
</PageHeader>

<section aria-label={t('stats')} aria-busy={loading}>
	{#if error}
		<Banner kind="error" title={errorMessage(error)} message={null}>
			<Button variant="secondary" onclick={load}>{t('retry')}</Button>
		</Banner>
	{/if}
	{#if stats.error}
		<Banner kind="error" title={errorMessage(stats.error)} message={null}>
			<Button variant="secondary" onclick={() => void stats.refresh()}>{t('retry')}</Button>
		</Banner>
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
		{#if !error && !stats.error}
			<SkeletonRows />
		{/if}
	{:else if shown.length === 0}
		<EmptyState message={t('noRules')} onclear={rows.length ? () => (query = '') : undefined} />
	{:else}
		<div class="space-y-3">
			{#each shown as row (row.name)}
				{@const state = statsChip(row)}
				{@const address = addressOf(row)}
				{@const target = targetOf(row)}
				{@const entry = row.entry}
				{#snippet hopDetail(stage: HopStage)}
					<HopDetail {entry} {stage} />
				{/snippet}
				{#snippet targetsDetail()}
					<RuleTargets name={row.name} {entry} {target} />
				{/snippet}
				<Disclosure
					prefix="stats-details"
					name={row.name}
					open={expanded.has(row.name)}
					ontoggle={() => toggleRow(row.name)}
					data-rule={row.name}
					bind:toggle={
						() => toggles.get(row.name) ?? null,
						(node) => (node ? toggles.set(row.name, node) : toggles.delete(row.name))
					}
				>
					{#snippet identity()}
						<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
							<a
								href={statsRoute('stats', row.name)}
								class="relative z-10 min-w-0 text-[15px] font-semibold [overflow-wrap:anywhere] text-fg hover:text-accent"
							>
								{row.name}
							</a>
							<StatusChip state={state.state} label={state.label} />
						</div>
						{#if row.rule}
							<p class="mt-0.5 text-xs text-fg-muted" data-mode>
								{isForward(row.rule) ? t('portForward') : t('proxy')}{#if remoteOf(row)}
									&nbsp;&middot; {t('remote')}{/if}
							</p>
						{/if}
					{/snippet}
					{#snippet detail()}
						<div class="text-[13px] text-fg" data-address>
							<p><Address address={address || DASH} /></p>
							{#if target}
								<p class="text-xs text-fg-muted">&rarr; <Address address={target} /></p>
							{/if}
						</div>
						{#if row.rule?.listen.virtual}
							<VirtualPeers
								side="listen"
								channel={row.rule.listen.virtual}
								{rules}
								self={row.name}
							/>
						{/if}
						{#if row.rule?.forward.virtual}
							<VirtualPeers
								side="forward"
								channel={row.rule.forward.virtual}
								{rules}
								self={row.name}
							/>
						{/if}
					{/snippet}
					{#snippet stats()}
						<TrafficDetail
							stats={entry?.stats}
							connectionsHref={statsRoute('connections', row.name)}
							trend={trend.of(row.name)}
						/>
					{/snippet}
					<ChainFlow
						layout="timeline"
						listenWay={statsWayOf(entry?.listen, row.rule?.listen.way)}
						forwardWay={statsWayOf(entry?.forward, row.rule?.forward.way)}
						{target}
						{address}
						hop={hopDetail}
						targetDetail={targetsDetail}
						targetTitle={t('targets')}
					/>
				</Disclosure>
			{/each}
		</div>
	{/if}
</section>
