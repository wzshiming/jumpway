<script lang="ts">
	import HelpTip from './HelpTip.svelte';

	// A section's legend with its explanation behind a circled question mark. The enclosing fieldset or form
	// names itself by `id` (aria-labelledby), so the help button stays out of the section's name; the
	// explanation is kept, visually hidden, under `id`-help for aria-describedby.
	interface Props {
		id: string;
		title: string;
		help?: string | null;
		// For a form that is the whole page: the page header already names and explains it.
		hidden?: boolean;
	}

	let { id, title, help = null, hidden = false }: Props = $props();
</script>

<legend class={hidden ? 'sr-only' : 'band-title flex items-center gap-1.5'}>
	<span {id}>{title}</span>
	{#if help && !hidden}
		<HelpTip concept={title} text={help} />
	{/if}
</legend>
{#if help}
	<p id="{id}-help" class="sr-only">{help}</p>
{/if}
