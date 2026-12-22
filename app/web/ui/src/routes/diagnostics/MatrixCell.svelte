<script lang="ts">
	import IconLoaderCircle from '~icons/lucide/loader-circle';
	import { LEVEL_TEXT, type LatencyLevel } from '../../lib/diagnostics';
	import { t } from '../../lib/i18n.svelte';

	// A cell of a comparison: turning while it is measured, its value once it was, a dash until then. Pressing it
	// measures it again.
	interface Props {
		busy: boolean;
		// Null until the cell was measured.
		level: LatencyLevel | null;
		value?: string;
		unit?: string;
		// What answered, under the value.
		sub?: string;
		// What the cell tells in full, to a pointer and to a screen reader.
		title?: string;
		disabled?: boolean;
		onclick: () => void;
	}

	let {
		busy,
		level,
		value = '',
		unit = '',
		sub = '',
		title = '',
		disabled = false,
		onclick
	}: Props = $props();
</script>

{#if busy}
	<IconLoaderCircle
		class="size-4 text-fg-subtle motion-safe:animate-spin"
		aria-label={t('loading')}
	/>
{:else if level}
	<button
		type="button"
		class="rounded text-left hover:underline disabled:no-underline"
		{title}
		aria-label={title}
		{disabled}
		{onclick}
		data-matrix-cell={level}
	>
		<span class="font-mono text-[13px] font-semibold tabular-nums {LEVEL_TEXT[level]}">
			{#if level === 'failed'}✕{:else}{value}<span
					class="ml-0.5 text-[11px] font-normal text-fg-muted">{unit}</span
				>{/if}
		</span>
		{#if sub && level !== 'failed'}
			<span class="block text-[11px] text-fg-subtle">{sub}</span>
		{/if}
	</button>
{:else}
	<button
		type="button"
		class="rounded text-fg-subtle hover:text-fg disabled:hover:text-fg-subtle"
		aria-label={t('test')}
		{disabled}
		{onclick}
	>
		—
	</button>
{/if}
