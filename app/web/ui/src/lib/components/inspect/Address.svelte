<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { hostOf } from '../../geo';
	import { isVirtualChannel } from '../../rule';
	import AddressTag from './AddressTag.svelte';
	import ChannelTag from './ChannelTag.svelte';

	// An IP address or domain name, with or without a port, the same way everywhere it appears:
	// its text in a monospace font, then its tag, which says where it is and opens a card about
	// it. A virtual://channel gets the channel's tag; anything else (a dash) is the text alone. Extra attributes go on the
	// text, whose classes set only its size, weight and colour.
	interface Props extends HTMLAttributes<HTMLElement> {
		address: string | null | undefined;
		// Shown instead of the address, e.g. a name it stands for.
		label?: string;
		class?: string;
		// False inside a detail card, which cannot open another.
		interactive?: boolean;
		// For an address being typed: see AddressTag.
		delay?: number;
	}

	let {
		address,
		label,
		class: textClass = '',
		interactive = true,
		delay = 0,
		...rest
	}: Props = $props();
	const host = $derived(address && hostOf(address) ? address : null);
	// A virtual://name address is a channel between rules, with a tag of its own.
	const channel = $derived.by(() => {
		const match = /^virtual:\/\/(.+)$/.exec(address?.trim() ?? '');
		return match && isVirtualChannel(match[1]) ? match[1] : null;
	});
</script>

<!-- Inline flow: the tag follows the text's last character instead of taking a line of its own. -->
<span class="max-w-full min-w-0 [overflow-wrap:anywhere]"
	><span class="align-top font-mono {textClass}" {...rest}>{label ?? address ?? ''}</span
	>{#if host}{' '}<AddressTag
			address={host}
			{interactive}
			{delay}
		/>{:else if channel}{' '}<ChannelTag name={channel} {interactive} />{/if}</span
>
