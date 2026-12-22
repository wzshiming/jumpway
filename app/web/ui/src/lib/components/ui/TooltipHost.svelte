<script lang="ts">
	import { TOOLTIP_ID, tooltipState } from '../../actions/tooltip.svelte';
	import { placeBelow, showInTopLayer, type Placement } from '../../dom';

	let element = $state<HTMLElement | null>(null);
	let at = $state<Placement>({ left: 0, top: 0 });
	let shown: HTMLElement | null = null;

	// Centred below the owner, or above it when there is no room below.
	$effect(() => {
		const owner = tooltipState.owner;
		const tip = element;
		// Placed again when the owner moved under it.
		void tooltipState.moves;
		if (!owner || !tip || !tooltipState.text) return;
		// It must be showing before it can be measured.
		if (shown !== tip) {
			if (!showInTopLayer(tip)) {
				const frame = requestAnimationFrame(() => {
					if (tip.isConnected && tooltipState.owner === owner && showInTopLayer(tip)) {
						shown = tip;
						at = placeBelow(owner, tip, 'center');
					}
				});
				return () => cancelAnimationFrame(frame);
			}
			shown = tip;
		}
		at = placeBelow(owner, tip, 'center');
	});
</script>

{#if tooltipState.visible}
	<div
		bind:this={element}
		role="tooltip"
		id={TOOLTIP_ID}
		popover="manual"
		class="pointer-events-none fixed inset-auto z-50 m-0 max-w-[min(360px,calc(100vw-16px))] overflow-visible rounded-md border-0 bg-fg px-2 py-1 text-xs break-all whitespace-pre-line text-canvas shadow-md"
		style:left="{at.left}px"
		style:top="{at.top}px"
	>
		{tooltipState.text}
	</div>
{/if}
