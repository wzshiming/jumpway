<script lang="ts">
	import { t } from '../../i18n.svelte';
	import { list } from '../../list';
	import { statsRoute } from '../../routes';
	import type { RuleStats } from '../../types';
	import Address from '../inspect/Address.svelte';

	// The target stage of a rule's chain on the stats page: the forward target, and how many
	// connections of the rule are open now, which the connections page lists.
	interface Props {
		name: string;
		entry: RuleStats | null;
		target: string;
	}

	let { name, entry, target }: Props = $props();

	const live = $derived(list(entry?.connections).length);
</script>

{#if target}
	<p class="text-[13px] text-fg"><Address address={target} /></p>
{/if}
{#if live > 0}
	<a
		href={statsRoute('connections', name)}
		class="text-[13px] text-link hover:underline"
		data-rule-live
	>
		{t('connectionCount', { count: live })}
	</a>
{:else}
	<!-- None open now; yet, while the rule has had none at all. -->
	<p class="text-[13px] text-fg-muted" data-rule-live>
		{t(entry?.stats.total ? 'noConnections' : 'noTargets')}
	</p>
{/if}
