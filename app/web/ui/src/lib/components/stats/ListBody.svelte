<script lang="ts" generics="T">
	import type { Snippet } from 'svelte';
	import EmptyState from '../ui/EmptyState.svelte';
	import SkeletonRows from '../ui/SkeletonRows.svelte';

	// The rows of a statistics list under its controls: skeleton rows until its first answer, then
	// its rows or what an empty list says.
	interface Props {
		// The rows to show; null until the list has its first answer.
		items: readonly T[] | null;
		// The first answer failed: the page's error banner says so, and no skeleton stands in.
		failed: boolean;
		// Each row's key, which keeps its element across polls.
		key: (item: T) => unknown;
		// The page's message for a list with nothing in it at all.
		empty: string;
		// Set when only the search and filters hide every row; clears them.
		onclear?: () => void;
		// One row.
		children: Snippet<[T]>;
		// The element holding the rows, while there are any.
		element?: HTMLElement | null;
	}

	let { items, failed, key, empty, onclear, children, element = $bindable(null) }: Props = $props();
</script>

{#if items === null}
	{#if !failed}
		<SkeletonRows />
	{/if}
{:else if items.length === 0}
	<EmptyState message={empty} {onclear} />
{:else}
	<div class="space-y-3" bind:this={element}>
		{#each items as item (key(item))}
			{@render children(item)}
		{/each}
	</div>
{/if}
