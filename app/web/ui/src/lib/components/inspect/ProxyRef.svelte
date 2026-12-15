<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { tooltip } from '../../actions/tooltip.svelte';
	import { displayURL, redactURL, serverOf } from '../../format';
	import Address from './Address.svelte';

	// A proxy URL anywhere it appears: its scheme, server and port as text, then the server's tag,
	// which opens the server's card. A URL with more than that (credentials, parameters) shows it,
	// credentials masked, on hover; so do the other URLs reaching the same server, when `urls` lists
	// them. Extra attributes go on the whole.
	interface Props extends HTMLAttributes<HTMLElement> {
		url: string;
		// Every URL of this server, `url` among them; the hover lists them when there are several.
		urls?: readonly string[];
		class?: string;
		// False inside a detail card, which cannot open another.
		interactive?: boolean;
		// For a URL being typed: see AddressTag.
		delay?: number;
	}

	let {
		url,
		urls,
		class: textClass = '',
		interactive = true,
		delay = 0,
		...rest
	}: Props = $props();
	const shown = $derived(displayURL(url));
	const masked = $derived((urls?.length ? urls : [url]).map(redactURL));
	const hint = $derived(masked.length > 1 || masked[0] !== shown ? masked.join('\n') : null);
</script>

<span class="max-w-full min-w-0" data-proxy-ref use:tooltip={hint} {...rest}
	><Address address={serverOf(url)} label={shown} class={textClass} {interactive} {delay} /></span
>
