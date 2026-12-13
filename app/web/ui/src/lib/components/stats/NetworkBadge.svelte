<script lang="ts">
	import type { Network } from '../../types';

	// TCP or UDP as a short chip, so the two transports of a target or connection tell apart at a glance.
	interface Props {
		network: Network | '' | undefined;
	}

	let { network }: Props = $props();
</script>

{#if network === 'tcp' || network === 'udp'}
	<span
		class="inline-flex shrink-0 items-center rounded-md px-1.5 py-0.5 font-mono text-[11px] leading-4 font-semibold tracking-wide {network ===
		'udp'
			? 'bg-accent-soft text-accent-strong'
			: 'bg-surface-2 text-fg-muted'}"
		data-network={network}
	>
		{network.toUpperCase()}
	</span>
{/if}
