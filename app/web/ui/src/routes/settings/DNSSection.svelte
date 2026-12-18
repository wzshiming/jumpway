<script lang="ts">
	import { onDestroy, untrack } from 'svelte';
	import { configsApi, errorMessage } from '../../lib/api';
	import Field from '../../lib/components/ui/Field.svelte';
	import {
		dnsChanged,
		dnsDraftFrom,
		dnsSnapshot,
		hostsEntriesText,
		readDNS,
		ruleOfVia,
		VIA_CAPTURE,
		VIA_DIRECT,
		viaRule,
		type DNSDraft,
		type DNSErrors
	} from '../../lib/dnsSettings';
	import { t } from '../../lib/i18n.svelte';
	import type { IPDraft } from '../../lib/ipSettings';
	import { createLoader } from '../../lib/loader.svelte';
	import type { DNS } from '../../lib/types';
	import { createSectionForm, type SectionRead } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// How the DNS queries the TUN and TPROXY entries capture are answered.
	interface Props {
		stored: DNS;
		defaults: DNS;
		// Proxy rules, whose ways can carry the queries.
		proxyRules: string[];
		family: IPDraft['family'];
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, defaults, proxyRules, family, shown, dirty = $bindable(false) }: Props = $props();

	const form = createSectionForm({
		section: 'dns',
		draftFrom: () => dnsDraftFrom(stored, defaults),
		snapshot: (draft: DNSDraft) => dnsSnapshot(draft, defaults),
		read: (draft): SectionRead<DNS, DNSErrors> => {
			const result = readDNS(draft, defaults);
			return result.ok ? { ok: true, body: result.dns } : result;
		},
		put: (body) => configsApi.updateDNS(body),
		ondirty: (value) => (dirty = value)
	});
	const mods = $derived(dnsChanged(form.draft, defaults));
	// A rule the config names that is no longer a proxy rule stays selectable, so it is not silently replaced.
	const rules = $derived.by(() => {
		const current = ruleOfVia(form.draft.via);
		return current !== null && !proxyRules.includes(current)
			? [current, ...proxyRules]
			: proxyRules;
	});

	// The hosts file of the system, shown while the switch is on: read again each time it shows, as the switch turns on
	// or the section is shown with it on, and on demand.
	const systemHosts = createLoader((signal) => configsApi.getSystemHosts(signal));
	const showSystemHosts = $derived(form.draft.systemHosts === 'on');
	$effect(() => {
		if (shown && showSystemHosts) untrack(() => systemHosts.load());
	});
	onDestroy(() => systemHosts.abort());

	// Reset puts a field's default back and clears the errors of the form.
	const reset = (
		key:
			'servers' | 'via' | 'idle' | 'fakeIP' | 'fakeRanges' | 'fakeFilter' | 'hosts' | 'systemHosts'
	) => form.reset(key, dnsDraftFrom(null, defaults)[key]);
</script>

<SettingsForm
	section="dns"
	{shown}
	title={t('dns')}
	{family}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
	bind:form={form.element}
>
	<Field
		id="dns-servers"
		changed={mods.servers}
		onreset={() => reset('servers')}
		label={t('dnsServers')}
		help={t('dnsServersHelp')}
		error={form.errors.dnsServers ? t(form.errors.dnsServers) : null}
	>
		{#snippet children({ describedBy, invalid })}
			<textarea
				id="dns-servers"
				class="textarea font-mono text-[13px]"
				rows="4"
				placeholder={t('dnsServersPlaceholder')}
				bind:value={form.draft.servers}
				oninput={() => (form.errors.dnsServers = undefined)}
				aria-invalid={invalid || undefined}
				aria-describedby={describedBy}
				autocapitalize="off"
				spellcheck="false"></textarea>
		{/snippet}
	</Field>
	<div class="mt-4 grid items-start gap-4 sm:grid-cols-2">
		<Field
			id="dns-via"
			changed={mods.via}
			onreset={() => reset('via')}
			label={t('dnsVia')}
			help={t('dnsViaHelp')}
		>
			{#snippet children({ describedBy })}
				<select
					id="dns-via"
					class="input"
					bind:value={form.draft.via}
					aria-describedby={describedBy}
				>
					<option value={VIA_CAPTURE}>{t('dnsViaCapture')}</option>
					<option value={VIA_DIRECT}>{t('dnsViaDirect')}</option>
					{#each rules as name (name)}
						<option value={viaRule(name)}>{t('downloadViaRule', { rule: name })}</option>
					{/each}
				</select>
			{/snippet}
		</Field>
		<Field
			id="dns-idle"
			changed={mods.idle}
			onreset={() => reset('idle')}
			label={t('dnsIdle')}
			help={t('dnsIdleHelp')}
			error={form.errors.dnsIdle ? t(form.errors.dnsIdle) : null}
		>
			{#snippet children({ describedBy, invalid })}
				<input
					id="dns-idle"
					class="input font-mono text-[13px]"
					type="text"
					inputmode="numeric"
					bind:value={form.draft.idle}
					oninput={() => (form.errors.dnsIdle = undefined)}
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
				/>
			{/snippet}
		</Field>
		<Field
			id="dns-fake-ip"
			changed={mods.fakeIP}
			onreset={() => reset('fakeIP')}
			label={t('dnsFakeIP')}
			help={t('dnsFakeIPHelp')}
		>
			{#snippet children({ describedBy })}
				<select
					id="dns-fake-ip"
					class="input"
					bind:value={form.draft.fakeIP}
					aria-describedby={describedBy}
				>
					<option value="">{t('dnsFakeIP.off')}</option>
					<option value="on">{t('dnsFakeIP.on')}</option>
				</select>
			{/snippet}
		</Field>
	</div>
	<!-- The ranges and the filter are kept while fake IP is off, for it to be turned on again as it was. -->
	{#if form.draft.fakeIP === 'on' || mods.fakeRanges || mods.fakeFilter}
		<div class="mt-4 grid items-start gap-4 sm:grid-cols-2">
			<Field
				id="dns-fake-ranges"
				changed={mods.fakeRanges}
				onreset={() => reset('fakeRanges')}
				label={t('dnsFakeRanges')}
				help={t('dnsFakeRangesHelp')}
				error={form.errors.dnsFakeRanges ? t(form.errors.dnsFakeRanges) : null}
			>
				{#snippet children({ describedBy, invalid })}
					<textarea
						id="dns-fake-ranges"
						class="textarea font-mono text-[13px]"
						rows="2"
						bind:value={form.draft.fakeRanges}
						oninput={() => (form.errors.dnsFakeRanges = undefined)}
						aria-invalid={invalid || undefined}
						aria-describedby={describedBy}
						autocapitalize="off"
						spellcheck="false"></textarea>
				{/snippet}
			</Field>
			<Field
				id="dns-fake-filter"
				changed={mods.fakeFilter}
				onreset={() => reset('fakeFilter')}
				label={t('dnsFakeFilter')}
				help={t('dnsFakeFilterHelp')}
				error={form.errors.dnsFakeFilter ? t(form.errors.dnsFakeFilter) : null}
			>
				{#snippet children({ describedBy, invalid })}
					<textarea
						id="dns-fake-filter"
						class="textarea font-mono text-[13px]"
						rows="4"
						bind:value={form.draft.fakeFilter}
						oninput={() => (form.errors.dnsFakeFilter = undefined)}
						aria-invalid={invalid || undefined}
						aria-describedby={describedBy}
						autocapitalize="off"
						spellcheck="false"></textarea>
				{/snippet}
			</Field>
		</div>
	{/if}
	<div class="mt-4 grid items-start gap-4 sm:grid-cols-2">
		<Field
			id="dns-hosts"
			changed={mods.hosts}
			onreset={() => reset('hosts')}
			label={t('dnsHosts')}
			help={t('dnsHostsHelp')}
			error={form.errors.dnsHosts ? t(form.errors.dnsHosts) : null}
		>
			{#snippet children({ describedBy, invalid })}
				<textarea
					id="dns-hosts"
					class="textarea font-mono text-[13px]"
					rows="4"
					placeholder={t('dnsHostsPlaceholder')}
					bind:value={form.draft.hosts}
					oninput={() => (form.errors.dnsHosts = undefined)}
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
					autocapitalize="off"
					spellcheck="false"></textarea>
			{/snippet}
		</Field>
		<div>
			<Field
				id="dns-system-hosts"
				changed={mods.systemHosts}
				onreset={() => reset('systemHosts')}
				label={t('dnsSystemHosts')}
				help={t('dnsSystemHostsHelp')}
			>
				{#snippet children({ describedBy })}
					<select
						id="dns-system-hosts"
						class="input"
						bind:value={form.draft.systemHosts}
						aria-describedby={describedBy}
					>
						<option value="">{t('dnsSystemHosts.off')}</option>
						<option value="on">{t('dnsSystemHosts.on')}</option>
					</select>
				{/snippet}
			</Field>
			{#if showSystemHosts}
				{@const file = systemHosts.value}
				<section class="mt-2" aria-labelledby="dns-system-hosts-file" data-system-hosts>
					<div class="flex flex-wrap items-center justify-between gap-x-3 text-xs text-fg-muted">
						<h3 id="dns-system-hosts-file" class="font-medium">
							{#if file?.error}
								{file.path}
							{:else if file}
								{t('dnsSystemHostsFile', { path: file.path, count: file.total })}
							{:else}
								{t('dnsSystemHostsFileUnread')}
							{/if}
						</h3>
						<button
							type="button"
							class="rounded text-accent hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:cursor-wait disabled:opacity-60 disabled:hover:no-underline"
							onclick={() => systemHosts.load()}
							disabled={systemHosts.loading}
						>
							{systemHosts.loading ? t('loading') : t('dnsSystemHostsReread')}
						</button>
					</div>
					{#if systemHosts.error}
						<p class="mt-1 text-xs text-danger" role="alert">{errorMessage(systemHosts.error)}</p>
					{:else if file?.error}
						<p class="mt-1 text-xs text-danger" role="alert">
							{t('dnsSystemHostsUnreadable', { error: file.error })}
						</p>
					{:else if file}
						<pre class="explain-text mt-1 max-h-48" data-system-hosts-entries>{hostsEntriesText(
								file.entries
							) || t('explainNone')}</pre>
						{#if file.total > (file.entries?.length ?? 0)}
							<p class="mt-1 text-xs text-fg-muted">
								{t('dnsSystemHostsFirst', { count: file.entries?.length ?? 0 })}
							</p>
						{/if}
					{/if}
				</section>
			{/if}
		</div>
	</div>
</SettingsForm>
