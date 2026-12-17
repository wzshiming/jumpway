<script lang="ts">
	import { t } from '../../i18n.svelte';
	import { list } from '../../list';
	import type { Hop, RuleStats } from '../../types';
	import ProxyRef from '../inspect/ProxyRef.svelte';
	import type { HopStage } from '../rules/ChainFlow.svelte';
	import TrafficDetail from './TrafficDetail.svelte';

	// One hop of a rule's chain on the stats page: its statistics and those of each of its URLs once
	// the server has seen it, else the configured URLs.
	interface Props {
		entry: RuleStats | null;
		stage: HopStage;
	}

	let { entry, stage }: Props = $props();

	const hop = $derived<Hop | null>(
		list(entry?.[stage.role]).find((candidate) => candidate.index === stage.index) ?? null
	);

	const parentOf = (hop: Hop) =>
		t('viaHop', {
			parent: hop.parent_index < 0 ? t('chainLocal') : t('hop', { number: hop.parent_index + 1 })
		});
</script>

{#if hop}
	<p class="text-xs text-fg-subtle" data-parent>{parentOf(hop)}</p>
	<div class="mt-2" data-hop-stats>
		<TrafficDetail stats={hop.stats} compact />
	</div>
	<ul class="mt-3 divide-y divide-line border-l-2 border-line pl-3">
		<!-- One slot per configured URL: two may show the same URL once its password is hidden. -->
		{#each list(hop.urls) as url, position (position)}
			<li class="py-2.5 first:pt-0 last:pb-0" data-url>
				<p class="mb-1.5 text-[13px] text-fg">
					<ProxyRef url={url.url} data-endpoint />
				</p>
				<TrafficDetail stats={url.stats} compact />
			</li>
		{/each}
	</ul>
{:else}
	<ul class="space-y-0.5">
		{#each stage.urls as url, position (position)}
			<li class="text-[13px] text-fg"><ProxyRef {url} data-endpoint /></li>
		{/each}
	</ul>
{/if}
