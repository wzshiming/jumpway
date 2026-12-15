<script lang="ts">
	import IconCircleAlert from '~icons/lucide/circle-alert';
	import IconGlobe from '~icons/lucide/globe';
	import IconInfo from '~icons/lucide/info';
	import { inspect } from '../../actions/inspect.svelte';
	import { describeLocation, flagOf, ipOf } from '../../geo';
	import { geo } from '../../geo.svelte';
	import { i18n, t } from '../../i18n.svelte';
	import { SCOPE_ICONS } from './scopeIcons';

	// The one tag every IP address and domain name carries: a public address's flag and country
	// code, or what kind of non-public address it is; for a domain name also the address it
	// resolved to here, for an IP address its latest domain name. While nothing is known it is an
	// info mark of the same shape. Hovering or clicking it opens the address's detail card; inside
	// a card it is the same tag without the card.
	interface Props {
		address: string;
		// False inside a detail card, which cannot open another.
		interactive?: boolean;
		// For an address being typed: look it up only once it has stayed the same this long, and
		// show the info mark meanwhile.
		delay?: number;
	}

	let { address, interactive = true, delay = 0 }: Props = $props();

	// The address as it was when it last stopped changing; with a delay even the first one waits,
	// as the tag can appear halfway through typing.
	let settled = $state('');
	$effect(() => {
		const next = address;
		if (!delay) return;
		const timer = setTimeout(() => (settled = next), delay);
		return () => clearTimeout(timer);
	});
	const current = $derived(!delay || settled === address ? address : null);
	const location = $derived(current ? geo.of(current) : undefined);
	const description = $derived(describeLocation(location, i18n.language));
	// Set for a domain name: the address it resolved to.
	const resolvedIP = $derived(
		!ipOf(address) && location?.resolved?.length ? (location.ip ?? '') : ''
	);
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
	const known = $derived(!!description && !!(label || resolvedIP || name || failed));
	const classes = $derived(
		// The negative margin keeps the tag inside the line of its text, so lines do not grow.
		'-my-0.5 inline-flex max-w-full min-w-0 shrink flex-wrap items-center gap-x-1 rounded-md bg-surface-2 px-1.5 py-0.5 text-left align-middle font-sans text-xs font-medium leading-4 ' +
			(scope || !known ? 'text-fg-subtle' : 'text-fg-muted')
	);
</script>

{#snippet content()}
	{#if !known}
		<IconInfo class="size-3" aria-hidden="true" />
	{/if}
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
{/snippet}

{#if interactive}
	<button
		type="button"
		class="relative z-10 cursor-help hover:bg-line {classes}"
		aria-label={known ? description : t('inspect.label', { value: address })}
		data-geo={known ? (location?.country ?? '') : undefined}
		data-geo-scope={known ? (scope ?? location?.scope ?? '') : undefined}
		data-geo-unknown={known ? undefined : ''}
		use:inspect={{ kind: 'address', value: address }}
	>
		{@render content()}
	</button>
{:else if known}
	<span class={classes} title={description} data-geo-static>{@render content()}</span>
{/if}
