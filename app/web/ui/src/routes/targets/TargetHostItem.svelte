<script lang="ts">
	import Disclosure from '../../lib/components/stats/Disclosure.svelte';
	import NetworkBadge from '../../lib/components/stats/NetworkBadge.svelte';
	import TrafficDetail from '../../lib/components/stats/TrafficDetail.svelte';
	import Address from '../../lib/components/inspect/Address.svelte';
	import ProxyRef from '../../lib/components/inspect/ProxyRef.svelte';
	import RuleRef from '../../lib/components/inspect/RuleRef.svelte';
	import HelpTip from '../../lib/components/ui/HelpTip.svelte';
	import Time from '../../lib/components/ui/Time.svelte';
	import { formatCount } from '../../lib/format';
	import { around, t } from '../../lib/i18n.svelte';
	import type { ObservedUse, TargetHostAggregate } from '../../lib/targets';
	import { trend } from '../../lib/trend.svelte';

	// One target host: the rules that reach it, any direct use seen in local sockets and its
	// traffic stay visible; the expansion lists each address of it and how it was reached.
	interface Props {
		host: TargetHostAggregate;
		expanded: boolean;
		ontoggle: (host: string) => void;
	}

	let { host, expanded, ontoggle }: Props = $props();

	// Host and address peaks are sums over targets, so they are only an upper bound.
	const peakHint = $derived(t('peakUpperBound'));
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
			<dd><Time value={observed.lastSeen} mode="ago" /></dd>
		</div>
	</dl>
{/snippet}

<Disclosure
	prefix="target-details"
	name={host.host}
	open={expanded}
	ontoggle={() => ontoggle(host.host)}
	data-target-host-row={host.host}
>
	{#snippet identity()}
		<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
			<Address address={host.host} class="text-[15px] font-semibold text-fg" data-host-name />
		</div>
	{/snippet}
	{#snippet detail()}
		{#if host.rules.length > 0}
			<div class="flex flex-wrap items-center gap-1.5 text-xs" data-usage>
				<span class="text-fg-subtle">{t('usedBy')}</span>
				{#each host.rules as rule (rule)}
					<RuleRef name={rule} />
				{/each}
			</div>
		{/if}
		{#if host.observed}
			<div class="mt-1 flex flex-wrap items-center gap-1.5 text-xs first:mt-0" data-observed>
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
						<Address address={endpoint.address} class="text-[13px] text-fg" data-address />
					</span>
					{#each endpoint.uses as use (use.rule + '\n' + use.via)}
						{@const [before, after] = around('viaEndpoint', 'endpoint')}
						<span class="max-w-full min-w-0 text-xs text-fg-muted" data-use>
							<RuleRef name={use.rule} />
							&middot;
							{#if use.via}
								{before}<ProxyRef url={use.via} />{after}
							{:else}
								{t('direct')}
							{/if}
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
