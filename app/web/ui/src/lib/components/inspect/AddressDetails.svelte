<script lang="ts">
	import { settingsRoute } from '../../routes';
	import IconCircleAlert from '~icons/lucide/circle-alert';
	import IconGlobe from '~icons/lucide/globe';
	import { countryName, flagOf, hostOf, ipOf, operatorOf, portOf } from '../../geo';
	import { geo } from '../../geo.svelte';
	import { i18n, t } from '../../i18n.svelte';
	import type { GeoLocation } from '../../types';
	import HelpTip from '../ui/HelpTip.svelte';
	import CopyButton from './CopyButton.svelte';
	import Address from './Address.svelte';
	import { SCOPE_ICONS } from './scopeIcons';

	// What an address is: for an IP address its network, country, operator and the domain names
	// seen resolving to it; for a domain name every address it resolves to, each with its own.
	interface Props {
		value: string;
	}

	let { value }: Props = $props();

	const ip = $derived(ipOf(value));
	const host = $derived(hostOf(value));
	const port = $derived(portOf(value));
	const kind = $derived(ip ? 'ip' : host ? 'domain' : 'other');
	const location = $derived(geo.of(value));
	// An address listed twice, as A and as an IPv4-mapped AAAA record, is shown once.
	const resolved = $derived([...new Set(location?.resolved ?? [])]);
	const names = $derived(location?.names ?? []);

	const scopeOf = (where: GeoLocation | undefined) =>
		where?.status === 'local' && where.scope && where.scope !== 'public' ? where.scope : null;
	const countryOf = (where: GeoLocation | undefined) =>
		where?.status === 'found' && where.country
			? `${flagOf(where.country)} ${countryName(where.country, i18n.language)} (${where.country})`
			: '';
</script>

{#snippet network(where: GeoLocation | undefined)}
	{@const scope = scopeOf(where)}
	{#if scope}
		{@const Icon = SCOPE_ICONS[scope]}
		<span class="inline-flex items-center gap-1" data-inspect-scope={scope}>
			<Icon class="size-3.5 shrink-0 text-fg-subtle" aria-hidden="true" />
			{t(`scopeHelp.${scope}`)}
		</span>
	{:else}
		<span data-inspect-scope="public">{t('inspect.publicScope')}</span>
	{/if}
{/snippet}

<header class="pr-7">
	<p class="text-xs text-fg-subtle" data-inspect-kind={kind}>
		{t(`inspect.kind.${kind}`)}{port ? ' · ' + t('inspect.port', { port }) : ''}
	</p>
	<div class="mt-0.5 flex items-start gap-1">
		<p class="min-w-0 pt-0.5 font-mono font-semibold [overflow-wrap:anywhere]" data-inspect-value>
			{ip ?? host ?? value}
		</p>
		<CopyButton value={ip ?? host ?? value} />
	</div>
</header>

{#if kind === 'other'}
	<p class="mt-2 text-fg-muted">{t('inspect.notAddress')}</p>
{:else if !location}
	<p class="mt-2 text-fg-muted" data-inspect-status="unknown">{t('inspect.unknown')}</p>
{:else if location.status === 'disabled'}
	<p class="mt-2 text-fg-muted" data-inspect-status="disabled">
		{t('inspect.disabled')}
		<a href={settingsRoute('ip-location')} class="text-accent hover:underline">{t('settings')}</a>
	</p>
{:else if location.status === 'pending'}
	<p class="mt-2 text-fg-muted" data-inspect-status="pending">{t('inspect.pending')}</p>
{:else}
	{#if location.status === 'failed'}
		<p class="mt-2 flex items-start gap-1.5 text-warning" data-inspect-status="failed">
			<IconCircleAlert class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
			<span class="[overflow-wrap:anywhere]"
				>{[t('geoFailed'), location.error].filter(Boolean).join(': ')}</span
			>
		</p>
	{/if}
	<dl class="mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1.5">
		{#if kind === 'domain'}
			<dt class="flex items-start gap-1 text-fg-subtle">
				{t('inspect.resolvesTo')}
				<HelpTip concept={t('inspect.resolvesTo')} text={t('inspect.resolvesToHelp')} />
			</dt>
			<dd class="min-w-0">
				{#if resolved.length}
					<ul class="space-y-1" data-inspect-resolved>
						{#each resolved as address (address)}
							{@const operator = operatorOf(geo.of(address))}
							<li class="min-w-0" data-inspect-ip={address}>
								<Address {address} interactive={false} />
								{#if operator}
									<span class="block text-xs [overflow-wrap:anywhere] text-fg-muted"
										>{operator}</span
									>
								{/if}
							</li>
						{/each}
					</ul>
				{:else}
					<span class="text-fg-muted">{t('inspect.notResolved')}</span>
				{/if}
			</dd>
		{:else}
			<dt class="text-fg-subtle">{t('inspect.network')}</dt>
			<dd class="min-w-0">{@render network(location)}</dd>
			{#if countryOf(location)}
				<dt class="text-fg-subtle">{t('inspect.location')}</dt>
				<dd class="min-w-0" data-inspect-country>{countryOf(location)}</dd>
			{/if}
			{#if operatorOf(location)}
				<dt class="text-fg-subtle">{t('inspect.as')}</dt>
				<dd class="min-w-0 [overflow-wrap:anywhere]" data-inspect-as>{operatorOf(location)}</dd>
			{/if}
			<!-- Loopback and LAN addresses have no names worth looking for. -->
			{#if names.length || location.names_pending || !scopeOf(location)}
				<dt class="flex items-start gap-1 text-fg-subtle">
					{t('inspect.names')}
					<HelpTip concept={t('inspect.names')} text={t('inspect.namesHelp')} />
				</dt>
				<dd class="min-w-0">
					{#if names.length}
						<ul class="space-y-0.5" data-inspect-names>
							{#each names as name (name)}
								<li class="flex min-w-0 items-center gap-1">
									<IconGlobe class="size-3 shrink-0 text-fg-subtle" aria-hidden="true" />
									<span class="font-mono [overflow-wrap:anywhere]">{name}</span>
								</li>
							{/each}
						</ul>
					{/if}
					{#if location.names_pending}
						<span class="text-fg-muted">{t('inspect.namesPending')}</span>
					{:else if !names.length}
						<span class="text-fg-muted">{t('inspect.noNames')}</span>
					{/if}
				</dd>
			{/if}
		{/if}
	</dl>
{/if}
