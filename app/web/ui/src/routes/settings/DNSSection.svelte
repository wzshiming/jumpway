<script lang="ts">
	import { onDestroy, untrack } from 'svelte';
	import { configsApi, errorMessage } from '../../lib/api';
	import BandTitle from '../../lib/components/ui/BandTitle.svelte';
	import { statusByName, markSourcesSaved } from '../../lib/listsSettings';
	import { createPoller } from '../../lib/polling.svelte';
	import {
		dnsDraftFrom,
		dnsSnapshot,
		hostsEntriesText,
		readDNS,
		type DNSDraft,
		type DNSErrors
	} from '../../lib/dnsSettings';
	import { t } from '../../lib/i18n.svelte';
	import type { IPDraft } from '../../lib/ipSettings';
	import { createLoader } from '../../lib/loader.svelte';
	import type { DNS, DNSChange } from '../../lib/types';
	import { createSectionForm, type SectionRead } from './sectionForm.svelte';
	import DNSGroupsField from './DNSGroupsField.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// The DNS, a row each by name, one of which may be the default, by which the TUN and TPROXY entries answer the
	// queries they capture when they name none. A rule can resolve by any of them.
	interface Props {
		stored: DNS;
		// Proxy rules, whose ways can carry the queries.
		proxyRules: string[];
		// The download rule of the configuration as saved, which a hosts file downloaded from a URL follows unless it
		// chooses otherwise; '' downloads it directly.
		downloadDefault: string;
		family: IPDraft['family'];
		shown: boolean;
		dirty?: boolean;
		// Told of the DNS each save saved, with the groups it renamed, for what names them elsewhere to follow.
		onsaved?: (dns: DNSChange) => void;
	}

	let {
		stored,
		proxyRules,
		downloadDefault,
		family,
		shown,
		dirty = $bindable(false),
		onsaved
	}: Props = $props();

	const form = createSectionForm({
		section: 'dns',
		draftFrom: () => dnsDraftFrom(stored),
		snapshot: (draft: DNSDraft) => dnsSnapshot(draft),
		read: (draft): SectionRead<DNS, DNSErrors> => {
			const result = readDNS(draft);
			return result.ok ? { ok: true, body: result.dns } : result;
		},
		put: (body) => configsApi.updateDNS(body),
		// The names the DNS are saved by are those the next save renames them from.
		saved: (body, draft) => {
			for (const group of draft.groups) {
				group.from = group.name;
				markSourcesSaved(group.hostsFiles);
			}
			onsaved?.(body);
			void hostsPoller.refresh();
		},
		ondirty: (value) => (dirty = value)
	});

	// The hosts file of the system, shown while a DNS answers by it: read again each time it shows, as a switch turns on
	// or the section is shown with one on, and on demand.
	const systemHosts = createLoader((signal) => configsApi.getSystemHosts(signal));
	const showSystemHosts = $derived(form.draft.groups.some((group) => group.systemHosts === 'on'));
	$effect(() => {
		if (shown && showSystemHosts) untrack(() => systemHosts.load());
	});
	onDestroy(() => systemHosts.abort());

	// A download takes a while: the state of the hosts files is polled while the section is shown with any.
	const hostsPoller = createPoller({ load: configsApi.hostsFileStatus, intervalMs: 3_000 });
	const hostsStatus = $derived(statusByName(hostsPoller.data));
	const hasHostsFiles = $derived(form.draft.groups.some((group) => group.hostsFiles.length > 0));
	$effect(() => {
		if (shown && hasHostsFiles) return untrack(() => hostsPoller.subscribe());
	});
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
	<fieldset aria-labelledby="dns-groups-heading" data-dns-groups>
		<BandTitle id="dns-groups-heading" title={t('dnsGroups')} help={t('dnsGroupsHelp')} />
		<DNSGroupsField
			bind:groups={form.draft.groups}
			bind:errors={() => form.errors.dnsGroups ?? {}, (value) => (form.errors.dnsGroups = value)}
			{proxyRules}
			{downloadDefault}
			{hostsStatus}
			onrefreshed={() => void hostsPoller.refresh()}
		/>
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
	</fieldset>
</SettingsForm>
