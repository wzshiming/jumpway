<script lang="ts">
	import type { Snippet } from 'svelte';
	import { nodeIndex } from '../../nodeIndex.svelte';
	import type { DraftErrors, HopDraft } from '../../ruleEditor';
	import ProxyEntries from './ProxyEntries.svelte';

	// One hop of a way as it is edited: the URLs of the servers that balance it, each typed or put
	// together in the URL builder.
	interface Props {
		hop: HopDraft;
		// Per-URL errors are read from `urls`, keyed by UrlDraft.id, and cleared as the row is edited.
		errors: DraftErrors;
		// Names the controls: those of the hop are <idPrefix>-hop-<id>…, its URLs <idPrefix>-url-<id>.
		idPrefix: string;
		title: string;
		// Opens the URL builder for the current text; resolves with the chosen URL or null.
		build: (current: string) => Promise<string | null>;
		// What is done with the hop as one of its way: moved, taken out.
		actions: Snippet;
		// What says more of the hop under its title.
		note?: string;
	}

	let {
		hop = $bindable(),
		errors = $bindable(),
		idPrefix,
		title,
		build,
		actions,
		note = ''
	}: Props = $props();

	const hopId = $derived(`${idPrefix}-hop-${hop.id}`);
</script>

<div class="flex flex-wrap items-center justify-between gap-2">
	<h4 id="{hopId}-title" class="text-sm font-medium">{title}</h4>
	<div class="flex items-center gap-0.5">
		{@render actions()}
	</div>
</div>
{#if note}
	<p class="text-xs text-fg-muted" data-hop-note>{note}</p>
{/if}
<div class="mt-2">
	<ProxyEntries
		bind:urls={hop.urls}
		errors={errors.urls}
		onclear={(id) => {
			if (errors.urls) delete errors.urls[id];
		}}
		{idPrefix}
		addId="{hopId}-add-url"
		known={nodeIndex.known}
		{build}
	/>
</div>
