<script lang="ts">
	import { t } from '../../i18n.svelte';
	import { list } from '../../list';
	import type { Nullable, PathHop } from '../../types';
	import Address from './Address.svelte';
	import ProxyRef from './ProxyRef.svelte';

	// The route a connection took: this machine, each proxy as it was dialed (or reused), then the
	// target, each proxy and the target in their usual form.
	interface Props {
		path: Nullable<PathHop[]> | readonly PathHop[];
		target?: string;
		// False inside a detail card, which cannot open another.
		interactive?: boolean;
	}

	let { path, target = '', interactive = true }: Props = $props();
	// Hop 1 is the exit node, so the dialing order is the reverse.
	const hops = $derived(
		list(path as Nullable<PathHop[]>)
			.slice()
			.reverse()
	);
</script>

<!-- Inline flow, as a sentence: a hop breaks only where it runs out of room. -->
<ol class="leading-5 [overflow-wrap:anywhere]" data-path-hops>
	<li class="inline text-fg-muted">{t('chainLocal')}</li>
	{#if !hops.length}
		<li class="inline text-fg-muted">
			{' '}<span class="text-fg-subtle" aria-hidden="true">→</span>
			{t('direct')}
		</li>
	{/if}
	{#each hops as hop (hop.index)}
		<li class="inline">
			{' '}<span class="text-fg-subtle" aria-hidden="true">→</span>
			{#if hop.url}
				<ProxyRef url={hop.url} {interactive} />
			{:else}
				<span class="text-fg-muted">{t('hop', { number: hop.index + 1 })}</span>
			{/if}
			{#if hop.dialed === false}
				<span class="text-xs text-fg-subtle">({t('reused')})</span>
			{/if}
		</li>
	{/each}
	<li class="inline">
		{' '}<span class="text-fg-subtle" aria-hidden="true">→</span>
		{#if target}
			<Address address={target} {interactive} />
		{:else}
			<span class="text-fg-muted">{t('chainTarget')}</span>
		{/if}
	</li>
</ol>
