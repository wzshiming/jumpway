<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { configsApi, geoApi } from '../../lib/api';
	import { busy } from '../../lib/busy.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import HelpTip from '../../lib/components/ui/HelpTip.svelte';
	import { sourceGroups, UPDATE_INTERVALS } from '../../lib/geo';
	import { geo } from '../../lib/geo.svelte';
	import { t, type MessageKey } from '../../lib/i18n.svelte';
	import type { WriteFailure } from '../../lib/settings';
	import { list, type GeoDatabaseStatus, type GeoSources, type IPLocation } from '../../lib/types';
	import { writeSection } from './save';
	import SettingsForm from './SettingsForm.svelte';

	// Where the country and operator of an IP address come from, and which addresses are looked up.
	interface Props {
		stored: IPLocation;
		sources: GeoSources;
		// Proxy rules, which can download the databases.
		proxyRules: string[];
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, sources, proxyRules, shown, dirty = $bindable(false) }: Props = $props();

	interface IPLocationDraft {
		enabled: boolean;
		resolveProxyHosts: boolean;
		resolveDomains: boolean;
		country: string;
		asn: string;
		interval: string;
		// The rule whose forward way downloads the databases; '' downloads them directly.
		downloadRule: string;
	}

	const DATABASE_POLL_MS = 3_000;

	// Defaults are saved as empty fields, so the config keeps following them.
	const read = (draft: IPLocationDraft): IPLocation => {
		const body: IPLocation = {};
		if (!draft.enabled) body.disabled = true;
		if (draft.country && draft.country !== sources.default_country)
			body.country_source = draft.country;
		if (draft.asn && draft.asn !== sources.default_asn) body.asn_source = draft.asn;
		if (draft.interval) body.update_interval = draft.interval;
		if (draft.downloadRule) body.download_rule = draft.downloadRule;
		if (!draft.resolveProxyHosts) body.resolve_proxy_hosts = false;
		if (!draft.resolveDomains) body.resolve_domains = false;
		return body;
	};
	const snapshot = (draft: IPLocationDraft) => JSON.stringify(read(draft));

	let ipLoc = $state<IPLocationDraft>(
		untrack(() => ({
			enabled: !stored.disabled,
			resolveProxyHosts: stored.resolve_proxy_hosts !== false,
			resolveDomains: stored.resolve_domains !== false,
			country: stored.country_source || sources.default_country,
			asn: stored.asn_source || sources.default_asn,
			interval: stored.update_interval ?? '',
			downloadRule: stored.download_rule ?? ''
		}))
	);
	let baseline = $state(untrack(() => snapshot(ipLoc)));
	let saving = $state(false);
	let failure = $state<WriteFailure | null>(null);
	let database = $state.raw<GeoDatabaseStatus | null>(null);

	$effect.pre(() => {
		dirty = snapshot(ipLoc) !== baseline;
	});

	// A saved interval outside the offered ones stays selectable.
	const intervals = $derived(
		UPDATE_INTERVALS.includes(ipLoc.interval as (typeof UPDATE_INTERVALS)[number])
			? [...UPDATE_INTERVALS]
			: [...UPDATE_INTERVALS, ipLoc.interval]
	);
	const intervalLabel = (value: string) =>
		(UPDATE_INTERVALS as readonly string[]).includes(value)
			? t(('interval.' + value) as MessageKey)
			: value;
	// A saved source the server no longer lists stays selectable, so it is not silently replaced.
	const withCurrent = (names: string[], current: string) =>
		current && !names.includes(current) ? [current, ...names] : names;
	const countryGroups = $derived(sourceGroups(withCurrent(list(sources.country), ipLoc.country)));
	const asnGroups = $derived(sourceGroups(withCurrent(list(sources.asn), ipLoc.asn)));
	const downloadRules = $derived(withCurrent(proxyRules, ipLoc.downloadRule));

	// The databases download on the first lookup; their state is polled while the page is open.
	onMount(() => {
		const polling = new AbortController();
		const poll = () =>
			geoApi.status(polling.signal).then(
				(status) => {
					if (!polling.signal.aborted) database = status;
				},
				() => {}
			);
		void poll();
		const timer = setInterval(poll, DATABASE_POLL_MS);
		return () => {
			clearInterval(timer);
			polling.abort();
		};
	});

	async function save() {
		if (busy.value) return;
		const body = read(ipLoc);
		await writeSection(
			() => configsApi.updateIPLocation(body),
			(value) => (saving = value),
			(value) => (failure = value),
			() => {
				baseline = snapshot(ipLoc);
				// Answers from the previous databases, or from while it was off, no longer hold.
				geo.reset();
			}
		);
	}
</script>

{#snippet sourceOptions(groups: typeof countryGroups, fallback: string)}
	{#each groups as group (group.provider)}
		<optgroup label={group.provider}>
			{#each group.sources as name (name)}
				<option value={name}>
					{name === fallback ? t('defaultSource', { name }) : name}
				</option>
			{/each}
		</optgroup>
	{/each}
{/snippet}

<SettingsForm
	section="ip-location"
	{shown}
	title={t('ipLocation')}
	help={t('ipLocationHint') +
		(sources.cache_dir ? ' ' + t('ipLocationCacheDir', { dir: sources.cache_dir }) : '')}
	{failure}
	{dirty}
	{saving}
	onsave={() => void save()}
	data-ip-location
>
	{#if sources.cache_dir}
		<p class="sr-only" data-cache-dir>
			{t('ipLocationCacheDir', { dir: sources.cache_dir })}
		</p>
	{/if}
	{#if database && database.state !== 'disabled'}
		<p
			class="mb-3 text-xs [overflow-wrap:anywhere] {database.state === 'failed'
				? 'text-danger'
				: 'text-fg-muted'}"
			role="status"
			data-database-state={database.state}
		>
			{t(`databaseState.${database.state}`)}{database.error ? ': ' + database.error : ''}
		</p>
	{/if}
	<label class="mb-3 inline-flex h-8 items-center gap-2 text-sm">
		<input
			type="checkbox"
			role="switch"
			class="size-4 accent-accent"
			bind:checked={ipLoc.enabled}
		/>
		{t('ipLocationEnabled')}
	</label>
	<div class="mb-1 flex items-center gap-1.5">
		<label class="inline-flex min-h-8 items-center gap-2 text-sm">
			<input
				type="checkbox"
				role="switch"
				class="size-4 accent-accent"
				bind:checked={ipLoc.resolveDomains}
				disabled={!ipLoc.enabled}
				aria-describedby="ip-location-resolve-hint"
			/>
			{t('resolveDomains')}
		</label>
		<HelpTip concept={t('resolveDomains')} text={t('resolveDomainsHint')} />
		<p id="ip-location-resolve-hint" class="sr-only">{t('resolveDomainsHint')}</p>
	</div>
	<div class="mb-1 flex items-center gap-1.5">
		<label class="inline-flex min-h-8 items-center gap-2 text-sm">
			<input
				type="checkbox"
				role="switch"
				class="size-4 accent-accent"
				checked={ipLoc.resolveDomains || ipLoc.resolveProxyHosts}
				onchange={(event) => (ipLoc.resolveProxyHosts = event.currentTarget.checked)}
				disabled={!ipLoc.enabled || ipLoc.resolveDomains}
				aria-describedby="ip-location-proxy-hint"
			/>
			{t('resolveProxyHosts')}
		</label>
		<HelpTip
			concept={t('resolveProxyHosts')}
			text={ipLoc.resolveDomains ? t('resolveProxyHostsIncluded') : t('resolveProxyHostsHint')}
		/>
		<p id="ip-location-proxy-hint" class="sr-only">
			{ipLoc.resolveDomains ? t('resolveProxyHostsIncluded') : t('resolveProxyHostsHint')}
		</p>
	</div>
	<div class="grid gap-4 md:grid-cols-2">
		<Field
			id="ip-location-country"
			label={t('countrySource')}
			changed={ipLoc.enabled && ipLoc.country !== sources.default_country}
			onreset={() => (ipLoc.country = sources.default_country)}
		>
			{#snippet children({ describedBy })}
				<select
					id="ip-location-country"
					class="input font-mono text-[13px]"
					bind:value={ipLoc.country}
					disabled={!ipLoc.enabled}
					aria-describedby={describedBy}
				>
					{@render sourceOptions(countryGroups, sources.default_country)}
				</select>
			{/snippet}
		</Field>
		<Field
			id="ip-location-asn"
			label={t('asnSource')}
			changed={ipLoc.enabled && ipLoc.asn !== sources.default_asn}
			onreset={() => (ipLoc.asn = sources.default_asn)}
		>
			{#snippet children({ describedBy })}
				<select
					id="ip-location-asn"
					class="input font-mono text-[13px]"
					bind:value={ipLoc.asn}
					disabled={!ipLoc.enabled}
					aria-describedby={describedBy}
				>
					{@render sourceOptions(asnGroups, sources.default_asn)}
				</select>
			{/snippet}
		</Field>
		<Field
			id="ip-location-interval"
			label={t('updateInterval')}
			changed={ipLoc.enabled && ipLoc.interval !== ''}
			onreset={() => (ipLoc.interval = '')}
		>
			{#snippet children({ describedBy })}
				<select
					id="ip-location-interval"
					class="input"
					bind:value={ipLoc.interval}
					disabled={!ipLoc.enabled}
					aria-describedby={describedBy}
				>
					{#each intervals as value (value)}
						<option {value}>{intervalLabel(value)}</option>
					{/each}
				</select>
			{/snippet}
		</Field>
		<Field
			id="ip-location-download"
			label={t('downloadThrough')}
			hint={t('downloadThroughHint')}
			changed={ipLoc.enabled && ipLoc.downloadRule !== ''}
			onreset={() => (ipLoc.downloadRule = '')}
		>
			{#snippet children({ describedBy })}
				<select
					id="ip-location-download"
					class="input"
					bind:value={ipLoc.downloadRule}
					disabled={!ipLoc.enabled}
					aria-describedby={describedBy}
				>
					<option value="">{t('downloadDirect')}</option>
					{#each downloadRules as name (name)}
						<option value={name}>{t('downloadViaRule', { rule: name })}</option>
					{/each}
				</select>
			{/snippet}
		</Field>
	</div>
</SettingsForm>
