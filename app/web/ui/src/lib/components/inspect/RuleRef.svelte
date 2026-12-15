<script lang="ts">
	import type { HTMLAnchorAttributes } from 'svelte/elements';
	import { inspect } from '../../actions/inspect.svelte';
	import { statsRoute } from '../../routes';

	// A rule named anywhere but its own item: the same chip on every page. Hovering or focusing it
	// opens the rule's card; a click goes to its traffic. Extra attributes go on the link.
	interface Props extends HTMLAnchorAttributes {
		name: string;
		// False inside a detail card, which cannot open another.
		interactive?: boolean;
	}

	let { name, interactive = true, ...rest }: Props = $props();
	const classes =
		'-my-0.5 inline-block max-w-full min-w-0 rounded-md bg-surface-2 px-1.5 py-0.5 align-middle font-sans text-xs leading-4 font-medium [overflow-wrap:anywhere] text-fg';
</script>

{#if interactive}
	<a
		href={statsRoute('stats', name)}
		class="relative z-10 hover:text-accent {classes}"
		data-rule-ref={name}
		use:inspect={{ kind: 'rule', name }}
		{...rest}>{name}</a
	>
{:else}
	<span class={classes} data-rule-ref={name}>{name}</span>
{/if}
