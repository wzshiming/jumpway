<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';
	import ErrorBanner from '../../lib/components/ui/ErrorBanner.svelte';
	import SkeletonRows from '../../lib/components/ui/SkeletonRows.svelte';

	// The body of a diagnostics page: why the ways did not load, a skeleton while they do, then the test.
	interface Props extends HTMLAttributes<HTMLElement> {
		label: string;
		loaded: boolean;
		loadError: unknown;
		onretry: () => void;
		// What shows whether or not the ways loaded, above the test.
		intro?: Snippet;
		children: Snippet;
	}

	let { label, loaded, loadError, onretry, intro, children, ...rest }: Props = $props();
</script>

<section aria-label={label} aria-busy={!loaded && !loadError} {...rest}>
	{#if loadError}
		<ErrorBanner error={loadError} {onretry} />
	{/if}
	{@render intro?.()}
	{#if loaded}
		{@render children()}
	{:else if !loadError}
		<SkeletonRows />
	{/if}
</section>
