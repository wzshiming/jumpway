<script lang="ts">
	import type { HTMLFieldsetAttributes } from 'svelte/elements';

	// A choice of several among a few, each a chip that is on or off: the ways to compare, the providers to ask.
	interface Props extends HTMLFieldsetAttributes {
		legend: string;
		items: readonly { key: string; label: string }[];
		chosen: readonly string[];
		onpick: (key: string) => void;
		disabled?: boolean;
	}

	let { legend, items, chosen, onpick, disabled = false, ...rest }: Props = $props();
</script>

<fieldset {...rest}>
	<legend class="field-label">{legend}</legend>
	<div class="flex flex-wrap gap-2">
		{#each items as item (item.key)}
			{@const on = chosen.includes(item.key)}
			<label
				class="inline-flex cursor-pointer items-center gap-2 rounded-md border px-2.5 py-1 text-sm {on
					? 'border-accent bg-accent-soft text-fg'
					: 'border-line bg-surface text-fg-muted'}"
			>
				<input
					type="checkbox"
					class="accent-accent"
					checked={on}
					{disabled}
					onchange={() => onpick(item.key)}
				/>
				{item.label}
			</label>
		{/each}
	</div>
</fieldset>
