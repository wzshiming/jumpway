<script lang="ts">
	import { inspect } from '../../actions/inspect.svelte';
	import { redactURL, schemeOf } from '../../format';
	import { hopHost } from '../../rule';

	// One hop of a chain where space is short: its first server's host as text, then a tag with
	// the protocol (and how many more servers balance the hop) that opens the hop's card with every
	// server. The same text-and-tag shape as an address.
	interface Props {
		// The hop's role, the card's title.
		title: string;
		urls: readonly string[];
	}

	let { title, urls }: Props = $props();
	const host = $derived(hopHost(urls[0] ?? ''));
	const schemes = $derived([...new Set(urls.map(schemeOf).filter(Boolean))].join('/'));
	const more = $derived(Math.max(urls.length - 1, 0));
	const label = $derived([title, ...urls.map(redactURL)].join('\n'));
</script>

<!-- The host gives way first (ellipsis) so a chain stays one line; the tag and its card keep every server. -->
<span class="flex max-w-full min-w-0 items-center">
	<span class="min-w-0 truncate font-mono text-[12px] text-fg">{host}</span>
	<button
		type="button"
		class="relative z-10 ml-1 inline-flex shrink-0 cursor-help items-center gap-1 rounded-md bg-surface-2 px-1.5 py-0.5 align-middle font-sans text-xs leading-4 font-medium whitespace-nowrap text-fg-muted hover:bg-line"
		aria-label={label}
		data-hop-tag
		use:inspect={{ kind: 'proxy', title, urls }}
		>{schemes || '?'}{#if more}{' '}<span>+{more}</span>{/if}</button
	>
</span>
