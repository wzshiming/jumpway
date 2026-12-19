<script lang="ts">
	import { inspect } from '../../actions/inspect.svelte';
	import { redactURL, schemeOf, serverOf } from '../../format';
	import { nodeIndex } from '../../nodeIndex.svelte';
	import { isNodeName, nodeURLs } from '../../nodes';
	import { hopHost } from '../../rule';
	import Address from './Address.svelte';

	// One hop of a chain where space is short: its first server's host as an address, with the tag
	// that says where it is, then a tag with
	// the protocol (and how many more servers balance the hop) that opens the hop's card with every
	// server. The same text-and-tag shape as an address.
	interface Props {
		// The hop's role, the card's title.
		title: string;
		urls: readonly string[];
		// For URLs being typed: see AddressTag.
		delay?: number;
	}

	let { title, urls, delay = 0 }: Props = $props();
	// A hop that names nodes goes through their URLs: it is shown by the name, and its card has the
	// URLs.
	const named = $derived(urls.some(isNodeName));
	$effect(() => {
		if (named) nodeIndex.ensure();
	});
	const resolved = $derived(
		named
			? urls.flatMap((url) =>
					isNodeName(url) && nodeIndex.known.has(url) ? nodeURLs(url, nodeIndex.known) : [url]
				)
			: urls
	);
	const host = $derived(isNodeName(urls[0] ?? '') ? urls[0] : hopHost(urls[0] ?? ''));
	const schemes = $derived([...new Set(resolved.map(schemeOf).filter(Boolean))].join('/'));
	const more = $derived(Math.max(resolved.length - 1, 0));
	const label = $derived([title, ...urls.map(redactURL)].join('\n'));
</script>

<!-- The host gives way first (ellipsis) so a chain stays one line; the tag and its card keep every server. -->
<span class="flex max-w-full min-w-0 items-center">
	<Address address={serverOf(resolved[0] ?? '')} label={host} class="text-[12px] text-fg" {delay} />
	<button
		type="button"
		class="tag relative z-10 ml-1 inline-flex shrink-0 cursor-help items-center gap-1 align-middle whitespace-nowrap text-fg-muted hover:bg-line"
		aria-label={label}
		data-hop-tag
		use:inspect={{ kind: 'proxy', title, urls: resolved }}
		>{schemes || '?'}{#if more}{' '}<span>+{more}</span>{/if}</button
	>
</span>
