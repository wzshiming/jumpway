<script lang="ts">
	import IconFilterX from '~icons/lucide/filter-x';
	import { t } from '../../i18n.svelte';
	import Button from './Button.svelte';

	// What an empty list says. Empty because of the search or filters: "No matches" and a button
	// that clears them; empty by itself: the page's own message.
	interface Props {
		// The page's message for a list with nothing in it at all.
		message: string;
		// Set when only the filters hide everything; clears every one of them.
		onclear?: () => void;
	}

	let { message, onclear }: Props = $props();
</script>

<div
	class="flex flex-wrap items-center gap-x-3 gap-y-2 text-sm text-fg-muted"
	data-empty={onclear ? 'filtered' : 'none'}
>
	<p>{onclear ? t('noMatches') : message}</p>
	{#if onclear}
		<Button variant="secondary" onclick={onclear}>
			<IconFilterX class="size-4" aria-hidden="true" />
			{t('clearFilters')}
		</Button>
	{/if}
</div>
