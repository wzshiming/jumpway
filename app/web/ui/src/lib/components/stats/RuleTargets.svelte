<script lang="ts">
	import { networkCounts } from '../../connections';
	import { around, t } from '../../i18n.svelte';
	import { statsRoute } from '../../routes';
	import { visibleTargets } from '../../statsRows';
	import { list } from '../../list';
	import type { RuleStats } from '../../types';
	import Address from '../inspect/Address.svelte';
	import ProxyRef from '../inspect/ProxyRef.svelte';
	import HelpTip from '../ui/HelpTip.svelte';
	import NetworkBadge from './NetworkBadge.svelte';
	import TrafficDetail from './TrafficDetail.svelte';

	// The target stage of a rule's chain on the stats page: the forward target, the counts of targets
	// and live connections, and the most recently active targets with their statistics.
	interface Props {
		name: string;
		entry: RuleStats | null;
		target: string;
	}

	let { name, entry, target }: Props = $props();

	const distinct = $derived(new Set(list(entry?.targets).map((item) => item.address)).size);
	const live = $derived(list(entry?.connections).length);
	const liveCounts = $derived(networkCounts(list(entry?.connections)));
	const evicted = $derived(entry?.targets_evicted ?? 0);
	const visible = $derived(visibleTargets(entry?.targets));
</script>

{#if target}
	<p class="text-[13px] text-fg"><Address address={target} /></p>
{/if}
{#if distinct === 0 && live === 0}
	<p class="text-[13px] text-fg-muted">{t('noTargets')}</p>
{:else}
	<p class="text-[13px] text-fg">{t('targetCount', { count: distinct })}</p>
	{#if live > 0}
		<a href={statsRoute('connections', name)} class="text-[13px] text-link hover:underline">
			{t('connectionCount', { count: live })}
		</a>
		<p class="text-xs text-fg-muted tabular-nums" data-network-counts>
			{t('networkCounts', liveCounts)}
		</p>
	{/if}
{/if}
{#if evicted > 0}
	<p class="flex flex-wrap items-center gap-x-1 text-xs text-fg-muted" data-evicted>
		{t('targetsEvicted', { count: evicted })}
		<HelpTip concept={t('targets')} text={t('help.targetsEvicted')} />
	</p>
{/if}
{#if visible.shown.length > 0}
	<ul class="mt-3 divide-y divide-line border-l-2 border-line pl-3" data-targets>
		{#each visible.shown as item (item.network + '\n' + item.address + '\n' + item.via)}
			<li class="py-2.5 first:pt-0 last:pb-0" data-target>
				<p class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1">
					<NetworkBadge network={item.network} />
					<Address address={item.address} class="text-[13px] text-fg" data-target-address />
				</p>
				{#if item.host}
					<p class="text-xs text-fg-muted">
						<Address address={item.host} data-target-host />
					</p>
				{/if}
				{#if item.via}
					{@const [before, after] = around('viaEndpoint', 'endpoint')}
					<p class="text-xs text-fg-muted" data-via>
						{before}<ProxyRef url={item.via} />{after}
					</p>
				{/if}
				<div class="mt-1.5">
					<TrafficDetail stats={item.stats} compact />
				</div>
			</li>
		{/each}
	</ul>
	{#if visible.total > visible.shown.length}
		<p class="mt-2 text-xs text-fg-muted" data-targets-more>
			{t('showingTargets', { shown: visible.shown.length, total: visible.total })}
		</p>
	{/if}
{/if}
