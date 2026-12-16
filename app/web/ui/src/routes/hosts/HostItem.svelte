<script lang="ts">
	import Disclosure from '../../lib/components/stats/Disclosure.svelte';
	import TrafficDetail from '../../lib/components/stats/TrafficDetail.svelte';
	import Address from '../../lib/components/inspect/Address.svelte';
	import ProxyRef from '../../lib/components/inspect/ProxyRef.svelte';
	import RuleRef from '../../lib/components/inspect/RuleRef.svelte';
	import HelpTip from '../../lib/components/ui/HelpTip.svelte';
	import { formatCount } from '../../lib/format';
	import type { EndpointUse, HostAggregate } from '../../lib/hosts';
	import { t } from '../../lib/i18n.svelte';
	import { trend } from '../../lib/trend.svelte';

	// One proxy host: the rules that use it and its traffic stay visible; the expansion lists each
	// endpoint on it and where the rules use that endpoint.
	interface Props {
		host: HostAggregate;
		expanded: boolean;
		ontoggle: (host: string) => void;
	}

	let { host, expanded, ontoggle }: Props = $props();

	// Host and endpoint peaks are sums over hop URLs, so they are only an upper bound.
	const peakHint = $derived(t('peakUpperBound'));

	// Where in the rule the endpoint sits, after the rule's own chip.
	const useRole = (use: EndpointUse) =>
		[
			'',
			t(use.way === 'listen' ? 'listenThrough' : 'exitChain'),
			t('hop', { number: use.index + 1 })
		].join(' · ');
</script>

<Disclosure
	prefix="host-details"
	name={host.host}
	open={expanded}
	ontoggle={() => ontoggle(host.host)}
	data-host={host.host}
>
	{#snippet identity()}
		<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
			<Address address={host.host} class="text-[15px] font-semibold text-fg" data-host-name />
		</div>
	{/snippet}
	{#snippet detail()}
		<div class="flex flex-wrap items-center gap-1.5 text-xs" data-usage>
			<span class="text-fg-subtle">{t('usedBy')}</span>
			{#each host.rules as rule (rule)}
				<RuleRef name={rule} />
			{/each}
		</div>
		<dl class="mt-1 flex items-center gap-x-1.5 text-xs">
			<dt class="flex items-center gap-1 text-fg-subtle">
				{t('endpoints')}
				<HelpTip concept={t('endpoints')} text={t('help.endpoints')} />
			</dt>
			<dd class="font-mono text-[13px] tabular-nums" data-endpoints>
				{formatCount(host.endpoints.length)}
			</dd>
		</dl>
	{/snippet}
	{#snippet stats()}
		<TrafficDetail
			stats={host.stats}
			{peakHint}
			latencyHelp={t('help.latencyAggregate')}
			trend={trend.ofHost(host.host)}
		/>
	{/snippet}
	<ul class="divide-y divide-line border-l-2 border-line pl-3">
		{#each host.endpoints as endpoint (endpoint.endpoint)}
			<li class="py-3 first:pt-0 last:pb-0" data-endpoint-row>
				<div class="mb-2 flex flex-wrap items-center gap-x-3 gap-y-1">
					<ProxyRef
						url={endpoint.endpoint}
						urls={endpoint.urls}
						class="text-[13px] text-fg"
						data-endpoint
					/>
					{#each endpoint.uses as use (use.rule + '/' + use.way + '/' + use.index)}
						<span class="max-w-full min-w-0 text-xs text-fg-muted" data-use>
							<RuleRef name={use.rule} />
							{useRole(use)}
						</span>
					{/each}
				</div>
				{#if host.endpoints.length > 1}
					<TrafficDetail
						stats={endpoint.stats}
						{peakHint}
						compact
						trend={trend.ofEndpoint(host.host, endpoint.endpoint)}
					/>
				{/if}
			</li>
		{/each}
	</ul>
</Disclosure>
