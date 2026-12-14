<script lang="ts">
	import type { Component } from 'svelte';
	import IconAsterisk from '~icons/lucide/asterisk';
	import IconCircleAlert from '~icons/lucide/circle-alert';
	import IconGlobe from '~icons/lucide/globe';
	import IconBuilding from '~icons/lucide/building-2';
	import IconCable from '~icons/lucide/cable';
	import IconHouse from '~icons/lucide/house';
	import IconLaptop from '~icons/lucide/laptop';
	import IconRadio from '~icons/lucide/radio';
	import IconRadioTower from '~icons/lucide/radio-tower';
	import { tooltip } from '../../actions/tooltip.svelte';
	import { describeLocation, flagOf } from '../../geo';
	import { geo } from '../../geo.svelte';
	import { i18n, t } from '../../i18n.svelte';
	import type { GeoScope } from '../../types';

	// What an address is: a public one's country flag and code (the AS in the tooltip), or what kind
	// of non-public address it is. For a domain name it also shows the address it resolved to on
	// this machine, and for an IP address its domain name. Renders nothing until the server answers,
	// and nothing while IP location is off; a failed lookup shows a warning that says why.
	interface Props {
		address: string | undefined | null;
	}

	let { address }: Props = $props();

	const SCOPE_ICONS: Record<Exclude<GeoScope, 'public'>, Component> = {
		loopback: IconLaptop,
		private: IconHouse,
		'link-local': IconCable,
		shared: IconBuilding,
		multicast: IconRadio,
		unspecified: IconAsterisk,
		broadcast: IconRadioTower
	};

	const location = $derived(geo.of(address));
	const description = $derived(describeLocation(location, i18n.language));
	// Set for a domain name: the address it resolved to.
	const resolvedIP = $derived(location?.resolved?.length ? (location.ip ?? '') : '');
	const scope = $derived(
		location?.status === 'local' && location.scope && location.scope !== 'public'
			? location.scope
			: null
	);
	const label = $derived(
		scope
			? t(`scope.${scope}`)
			: location?.status === 'found'
				? location.country || (location.asn ? 'AS' + location.asn : '')
				: ''
	);
	const ScopeIcon = $derived(scope ? SCOPE_ICONS[scope] : null);
	// Set for an IP address: its latest domain name, and how many more there are.
	const name = $derived(location?.names?.[0] ?? '');
	const moreNames = $derived(Math.max((location?.names?.length ?? 0) - 1, 0));
	const failed = $derived(location?.status === 'failed');
</script>

{#if description && (label || resolvedIP || name || failed)}
	<button
		type="button"
		class="relative z-10 inline-flex max-w-full min-w-0 shrink cursor-default flex-wrap items-center gap-x-1 rounded-md px-1.5 py-0.5 text-left font-sans text-xs font-medium {scope
			? 'bg-surface-2 text-fg-subtle'
			: 'bg-surface-2 text-fg-muted'}"
		aria-label={description}
		data-geo={location?.country ?? ''}
		data-geo-scope={scope ?? location?.scope ?? ''}
		use:tooltip={description}
	>
		{#if resolvedIP}
			<span aria-hidden="true" class="font-mono [overflow-wrap:anywhere]" data-geo-ip
				>{'→ ' + resolvedIP}</span
			>
		{/if}
		{#if name}
			<span aria-hidden="true" class="inline-flex min-w-0 items-center gap-1" data-geo-name>
				<IconGlobe class="size-3 shrink-0" aria-hidden="true" />
				<span class="font-mono [overflow-wrap:anywhere]">{name}</span>
				{#if moreNames}<span class="whitespace-nowrap">+{moreNames}</span>{/if}
			</span>
		{/if}
		{#if failed && !label}
			<span aria-hidden="true" class="inline-flex items-center text-warning" data-geo-failed>
				<IconCircleAlert class="size-3" aria-hidden="true" />
			</span>
		{/if}
		{#if label}
			<span aria-hidden="true" class="inline-flex items-center gap-1 whitespace-nowrap">
				{#if ScopeIcon}
					<ScopeIcon class="size-3" aria-hidden="true" />
				{:else if location?.country}
					<span>{flagOf(location.country)}</span>
				{/if}
				{label}
			</span>
		{/if}
	</button>
{/if}
