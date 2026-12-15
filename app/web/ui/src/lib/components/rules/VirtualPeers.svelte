<script lang="ts">
	import { t } from '../../i18n.svelte';
	import { isVirtualChannel, virtualPeers, type VirtualSide } from '../../rule';
	import type { Rule } from '../../types';
	import RuleRef from '../inspect/RuleRef.svelte';

	// Peer links describe configuration, not runtime health.
	interface Props {
		side: VirtualSide;
		channel: string;
		rules: readonly Rule[] | null;
		self?: string;
	}

	let { side, channel, rules, self = '' }: Props = $props();

	const name = $derived(channel.trim());
	const peers = $derived(
		rules && isVirtualChannel(name) ? virtualPeers(rules, side, name, self) : null
	);
</script>

{#if peers?.length}
	<p
		class="mt-1 font-sans text-xs break-normal [overflow-wrap:anywhere] text-fg-muted"
		data-virtual-peers
	>
		{t(side === 'listen' ? 'virtualIncoming' : 'virtualOutgoing')}
		{#each peers as peer, index (peer.name)}
			{index ? ' ' : ''}<RuleRef name={peer.name} />
		{/each}
	</p>
{:else if peers && side === 'forward'}
	<p
		class="mt-1 font-sans text-xs break-normal [overflow-wrap:anywhere] text-warning"
		data-virtual-peers
	>
		{t('virtualNoListener')}
	</p>
{/if}
