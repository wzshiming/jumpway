<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';

	// One stage of a chain read down as a timeline: its marker in a circle on the line, and what it
	// is beside it. The line goes on down from the marker to what comes next.
	interface Props extends HTMLAttributes<HTMLLIElement> {
		marker: Snippet;
		children: Snippet;
		// Whether something comes after it, which the line goes on to.
		connected: boolean;
		// This machine, the stage the chain turns at.
		accent?: boolean;
	}

	let { marker, children, connected, accent = false, ...rest }: Props = $props();
</script>

<li class="relative flex gap-3" {...rest}>
	<span
		class="mt-px flex size-6 shrink-0 items-center justify-center rounded-full border bg-surface {accent
			? 'border-accent text-accent'
			: 'border-line-strong text-fg-muted'}"
		aria-hidden="true"
	>
		{@render marker()}
	</span>
	{#if connected}
		<span class="absolute top-7 -bottom-4 left-3 w-px bg-line" aria-hidden="true"></span>
	{/if}
	<div class="min-w-0 flex-1 pt-0.5">
		{@render children()}
	</div>
</li>
