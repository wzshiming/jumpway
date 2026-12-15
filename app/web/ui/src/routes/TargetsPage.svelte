<script lang="ts">
	import { onMount } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { tooltip } from '../lib/actions/tooltip.svelte';
	import { errorMessage } from '../lib/api';
	import Disclosure from '../lib/components/stats/Disclosure.svelte';
	import ListControls from '../lib/components/stats/ListControls.svelte';
	import NetworkBadge from '../lib/components/stats/NetworkBadge.svelte';
	import StatsToolbar from '../lib/components/stats/StatsToolbar.svelte';
	import TrafficDetail from '../lib/components/stats/TrafficDetail.svelte';
	import Banner from '../lib/components/ui/Banner.svelte';
	import Button from '../lib/components/ui/Button.svelte';
	import GeoTag from '../lib/components/ui/GeoTag.svelte';
	import HelpTip from '../lib/components/ui/HelpTip.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import SkeletonRows from '../lib/components/ui/SkeletonRows.svelte';
	import { retainFocus } from '../lib/focus.svelte';
	import { displayURL, formatAgo, formatCount, formatDateTime, redactURL } from '../lib/format';
	import {
		DEFAULT_HOST_SORT,
		HOST_SORT_KEYS,
		hostSortLabel,
		sortHosts,
		type HostSort
	} from '../lib/hosts';
	import { i18n, t } from '../lib/i18n.svelte';
	import { observedTargets } from '../lib/processes.svelte';
	import { statsRoute } from '../lib/routes';
	import { stats } from '../lib/stats.svelte';
	import {
		aggregateTargetHosts,
		filterTargetHosts,
		TARGET_FILTERS,
		targetHostname,
		type ObservedUse,
		type TargetFilter,
		type TargetUse
	} from '../lib/targets';
	import { trend } from '../lib/trend.svelte';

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
	// Host and address peaks are sums over targets, so they are only an upper bound.
	const peakHint = $derived(t('peakUpperBound'));

	const expanded = new SvelteSet<string>();

	const useLabel = (use: TargetUse) =>
		[use.rule, use.via ? t('viaEndpoint', { endpoint: displayURL(use.via) }) : t('direct')].join(
			' · '
		);

	const FILTER_LABELS = {
		'': 'allTargetHosts',
		rules: 'targetsThroughRules',
		direct: 'targetsDirect'
	} as const;

	function toggleRow(host: string) {
		if (expanded.has(host)) expanded.delete(host);
		else expanded.add(host);
	}
</script>

{#snippet directChip(observed: ObservedUse, help: boolean)}
	<span class="rounded-md bg-warning-soft px-1.5 py-0.5 text-warning" data-direct>
		{t('observedDirect')}
	</span>
	{#if help}
		<HelpTip concept={t('observedDirect')} text={t('help.observedDirect')} />
	{/if}
	{#each observed.processes as name (name)}
		<span
			class="max-w-full min-w-0 rounded-md border border-line px-1.5 py-0.5 [overflow-wrap:anywhere] text-fg-muted"
			data-observed-process
		>
			{name}
		</span>
	{/each}
{/snippet}

{#snippet observedSummary(observed: ObservedUse)}
	<dl
		class="grid grid-cols-3 gap-x-4 gap-y-2 font-mono text-[13px] tabular-nums"
		data-observed-summary
	>
		<div class="min-w-0">
			<dt class="mb-0.5 font-sans text-[11px] text-fg-subtle">{t('observedOpen')}</dt>
			<dd data-observed-open>{formatCount(observed.open)}</dd>
		</div>
		<div class="min-w-0">
			<dt class="mb-0.5 font-sans text-[11px] text-fg-subtle">{t('observedConnections')}</dt>
			<dd data-observed-connections>{formatCount(observed.connections)}</dd>
		</div>
		<div class="min-w-0">
			<dt class="mb-0.5 font-sans text-[11px] text-fg-subtle">{t('observedLastSeen')}</dt>
			<dd use:tooltip={formatDateTime(observed.lastSeen)}>{formatAgo(observed.lastSeen)}</dd>
		</div>
	</dl>
{/snippet}

<PageHeader title={t('page.targets')} description={null} help={t('help.page.targets')}>
	<StatsToolbar />
</PageHeader>

<section aria-label={t('targetHosts')} aria-busy={!stats.data && !stats.error}>
	{#if stats.error}
		<Banner kind="error" title={errorMessage(stats.error)} message={null}>
			<Button variant="secondary" onclick={() => void stats.refresh()}>{t('retry')}</Button>
		</Banner>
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
	{#if !stats.data}
		{#if !stats.error}
			<SkeletonRows />
		{/if}
	{:else if hosts.length === 0}
		<p class="text-sm text-fg-muted">{t('noTargetHosts')}</p>
	{:else if shown.length === 0}
		<p class="text-sm text-fg-muted">{t('noMatches')}</p>
	{:else}
		<div class="space-y-3">
			{#each shown as host (host.host)}
				<Disclosure
					prefix="target-details"
					name={host.host}
					open={expanded.has(host.host)}
					ontoggle={() => toggleRow(host.host)}
					data-target-host-row={host.host}
				>
					{#snippet identity()}
						<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
							<p
								class="font-mono text-[15px] font-semibold [overflow-wrap:anywhere] text-fg"
								data-host-name
							>
								{host.host}
							</p>
							<GeoTag address={host.host} />
						</div>
					{/snippet}
					{#snippet detail()}
						{#if host.rules.length > 0}
							<div class="flex flex-wrap items-center gap-1.5 text-xs" data-usage>
								<span class="text-fg-subtle">{t('usedBy')}</span>
								{#each host.rules as rule (rule)}
									<a
										href={statsRoute('stats', rule)}
										class="relative z-10 max-w-full min-w-0 rounded-md bg-surface-2 px-1.5 py-0.5 [overflow-wrap:anywhere] text-fg hover:text-accent"
									>
										{rule}
									</a>
								{/each}
							</div>
						{/if}
						{#if host.observed}
							<div
								class="mt-1 flex flex-wrap items-center gap-1.5 text-xs first:mt-0"
								data-observed
							>
								{@render directChip(host.observed, true)}
							</div>
						{/if}
						<dl class="mt-1 flex items-center gap-x-1.5 text-xs">
							<dt class="flex items-center gap-1 text-fg-subtle">
								{t('addresses')}
								<HelpTip concept={t('addresses')} text={t('help.targetAddresses')} />
							</dt>
							<dd class="font-mono text-[13px] tabular-nums" data-addresses>
								{formatCount(host.endpoints.length)}
							</dd>
						</dl>
					{/snippet}
					{#snippet stats()}
						{#if host.rules.length > 0 || !host.observed}
							<TrafficDetail
								stats={host.stats}
								{peakHint}
								latencyHelp={t('help.latencyAggregate')}
								trend={trend.ofTarget(host.host)}
							/>
						{:else}
							{@render observedSummary(host.observed)}
						{/if}
					{/snippet}
					<ul class="divide-y divide-line border-l-2 border-line pl-3">
						{#each host.endpoints as endpoint (endpoint.key)}
							<li class="py-3 first:pt-0 last:pb-0" data-address-row>
								<div class="mb-2 flex flex-wrap items-center gap-x-3 gap-y-1">
									<span class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1">
										<NetworkBadge network={endpoint.network} />
										<span
											class="max-w-full min-w-0 font-mono text-[13px] [overflow-wrap:anywhere] text-fg"
											data-address
										>
											{endpoint.address}
										</span>
										{#if targetHostname(endpoint.address) !== host.host}
											<GeoTag address={endpoint.address} />
										{/if}
									</span>
									{#each endpoint.uses as use (use.rule + '\n' + use.via)}
										<span
											class="max-w-full min-w-0 rounded-md border border-line px-1.5 py-0.5 text-xs [overflow-wrap:anywhere] text-fg-muted"
											data-use
											use:tooltip={use.via ? redactURL(use.via) : null}
										>
											{useLabel(use)}
										</span>
									{/each}
									{#if endpoint.observed}
										<span class="flex flex-wrap items-center gap-1.5 text-xs">
											{@render directChip(endpoint.observed, false)}
										</span>
									{/if}
								</div>
								{#if host.endpoints.length > 1}
									{#if endpoint.uses.length > 0 || !endpoint.observed}
										<TrafficDetail
											stats={endpoint.stats}
											{peakHint}
											compact
											trend={trend.ofTargetEndpoint(host.host, endpoint.key)}
										/>
									{:else}
										{@render observedSummary(endpoint.observed)}
									{/if}
								{/if}
							</li>
						{/each}
					</ul>
				</Disclosure>
			{/each}
		</div>
	{/if}
</section>
