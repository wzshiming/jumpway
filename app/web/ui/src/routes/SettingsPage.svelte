<script lang="ts">
	import { onMount } from 'svelte';
	import { shortcut } from '../lib/actions/shortcut';
	import { configsApi, geoApi, privilegedApi } from '../lib/api';
	import ErrorBanner from '../lib/components/ui/ErrorBanner.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import Skeleton from '../lib/components/ui/Skeleton.svelte';
	import { t } from '../lib/i18n.svelte';
	import { ipDraftFrom, type IPDraft } from '../lib/ipSettings';
	import { createLoader } from '../lib/loader.svelte';
	import { pageOfSection, SETTINGS_SECTIONS, type SettingsSection } from '../lib/routes';
	import { isForward } from '../lib/rule';
	import {
		cleanSections,
		SECTION_LABELS,
		sectionHelp,
		settingsDirty
	} from '../lib/settingsSections.svelte';
	import { list } from '../lib/list';
	import { sourceDefaults } from '../lib/listsSettings';
	import { status } from '../lib/status.svelte';
	import type {
		Address,
		Defaults,
		DefaultSettings,
		DNS,
		FakeIP,
		GeoSources,
		IP,
		IPLocation,
		NoProxy,
		SystemProxy,
		CompatibilityOption,
		PrivilegedStatus,
		TPROXY,
		CaptureShare,
		TUN,
		UDP
	} from '../lib/types';
	import { guardUnsaved } from '../lib/unsavedGuard.svelte';
	import AuthorizationSection from './settings/AuthorizationSection.svelte';
	import CompatibilitySection from './settings/CompatibilitySection.svelte';
	import DefaultsSection from './settings/DefaultsSection.svelte';
	import DNSSection from './settings/DNSSection.svelte';
	import FakeIPSection from './settings/FakeIPSection.svelte';
	import IPLocationSection from './settings/IPLocationSection.svelte';
	import IPSection from './settings/IPSection.svelte';
	import LanguageSection from './settings/LanguageSection.svelte';
	import NoProxySection from './settings/NoProxySection.svelte';
	import SystemProxySection from './settings/SystemProxySection.svelte';
	import { shownSection, showSection } from './settings/save';
	import StartupSection from './settings/StartupSection.svelte';
	import TPROXYSection from './settings/TPROXYSection.svelte';
	import TransparentSection from './settings/TransparentSection.svelte';
	import TUNSection from './settings/TUNSection.svelte';
	import UDPSection from './settings/UDPSection.svelte';
	import WebUISection from './settings/WebUISection.svelte';

	// Fifteen sections, each a form of its own with an address of its own: saving one never touches
	// another's draft or dirty state. Every section stays mounted while the page is open, so moving
	// between them keeps their drafts. The IP, UDP, fake IP, TUN and TPROXY forms show the defaults in
	// unset fields and save only what differs. The language and the launch at startup are the
	// status's, as the tray changes them too: a change of one, from here or from the tray, starts
	// its form again. The IP location and the hosts files of the DNS show the defaults they follow
	// as saved, which a save of the defaults changes.

	interface Stored {
		web: Address;
		noProxy: NoProxy;
		systemProxy: SystemProxy;
		ip: IP;
		udp: UDP;
		dns: DNS;
		fakeIP: FakeIP;
		tun: TUN;
		tproxy: TPROXY;
		captureShare: CaptureShare;
		compatibility: CompatibilityOption[];
		defaults: Defaults;
		ipLocation: IPLocation;
		defaultSettings: DefaultSettings;
		// The server's own update interval of the hosts files, where the defaults set none.
		defaultUpdateInterval: string;
		sources: GeoSources;
		privileged: PrivilegedStatus;
		proxyRules: string[];
	}

	// Which sections hold unsaved edits, as each section reports them.
	let dirtyBy = $state(cleanSections());
	// The family the saved IP settings keep, which UDP, DNS, TUN and TPROXY follow; '' keeps both.
	let keptFamily = $state<IPDraft['family']>('');
	// The share of the traffic and the TUN and TPROXY settings as saved since the page loaded: a save of the share
	// writes their rules and the mode their defaults follow, which the TUN and TPROXY forms then take again; a save of
	// either has the share read again. Each version renews the forms it keys.
	let captureShare = $state<CaptureShare | null>(null);
	let captureStored = $state<{ tun: TUN; tproxy: TPROXY; defaults: Defaults } | null>(null);
	let captureVersion = $state(0);
	let shareVersion = $state(0);
	async function refreshCapture() {
		const [tun, tproxy, defaults, share] = await Promise.all([
			configsApi.getTUN(),
			configsApi.getTPROXY(),
			configsApi.getDefaults(),
			configsApi.getCaptureShare()
		]);
		captureStored = { tun, tproxy, defaults };
		captureShare = share;
		captureVersion++;
	}
	async function refreshShare() {
		captureShare = await configsApi.getCaptureShare();
		shareVersion++;
	}
	// The names of the DNS other than the default one as saved, which TUN and TPROXY choose from, and those the last
	// save of the DNS renamed, which they follow; the DNS form tells both as it saves.
	let dnsNames = $state<string[]>([]);
	let dnsDefault = $state<string | null>(null);
	let dnsRenamed = $state<Record<string, string>>({});
	// The defaults as saved, which the IP location and the hosts files that choose nothing of their own follow. The
	// defaults form tells them as it saves.
	let defaultSettings = $state<DefaultSettings>({});
	const groupNames = (dns: DNS) => list(dns.groups).map((group) => group.name);
	const defaultName = (dns: DNS) => list(dns.groups).find((group) => group.default)?.name ?? null;
	let container = $state<HTMLElement | null>(null);

	async function fetchStored(signal: AbortSignal): Promise<Stored> {
		const [
			web,
			noProxy,
			systemProxy,
			ip,
			udp,
			dns,
			fakeIP,
			tun,
			tproxy,
			captureShare,
			compatibility,
			defaults,
			ipLocation,
			savedDefaults,
			routing,
			sources,
			privileged,
			rules
		] = await Promise.all([
			configsApi.getWebUI(signal),
			configsApi.getNoProxy(signal),
			configsApi.getSystemProxy(signal),
			configsApi.getIP(signal),
			configsApi.getUDP(signal),
			configsApi.getDNS(signal),
			configsApi.getFakeIP(signal),
			configsApi.getTUN(signal),
			configsApi.getTPROXY(signal),
			configsApi.getCaptureShare(signal),
			configsApi.listCompatibility(signal),
			configsApi.getDefaults(signal),
			configsApi.getIPLocation(signal),
			configsApi.getDefaultSettings(signal),
			configsApi.getRouting(signal),
			geoApi.sources(signal),
			privilegedApi.get(signal),
			configsApi.listRules(signal)
		]);
		return {
			web,
			noProxy,
			systemProxy: systemProxy ?? {},
			ip,
			udp,
			dns,
			fakeIP,
			tun,
			tproxy,
			captureShare,
			compatibility: list(compatibility),
			defaults,
			ipLocation,
			defaultSettings: savedDefaults ?? {},
			defaultUpdateInterval: routing.default_update_interval,
			sources,
			privileged,
			proxyRules: list(rules)
				.filter((rule) => !isForward(rule))
				.map((rule) => rule.name)
		};
	}

	const loader = createLoader(fetchStored, (loaded) => {
		keptFamily = ipDraftFrom(loaded.ip, loaded.defaults.ip).family;
		dnsNames = groupNames(loaded.dns);
		dnsDefault = defaultName(loaded.dns);
		dnsRenamed = {};
		defaultSettings = loaded.defaultSettings;
	});
	const stored = $derived(loader.value);
	const hostsDefaults = $derived(
		sourceDefaults(defaultSettings, stored?.defaultUpdateInterval ?? '')
	);

	const section = $derived(shownSection());
	const sharedLanguage = $derived(status.data?.language ?? null);
	const sharedStartup = $derived(status.data?.startup ?? null);
	const dirty = $derived(SETTINGS_SECTIONS.some((key) => dirtyBy[key]));
	// Each section is a page of its own: its explanation goes behind the header's question mark.
	// The TUN and TPROXY sections show on the page of the transparent proxy.
	const page = $derived(pageOfSection(section));
	const help = $derived(sectionHelp(page, stored?.sources.cache_dir));

	onMount(() => {
		loader.load();
		return () => {
			loader.abort();
			settingsDirty.clear();
		};
	});

	// Another section of this page is no leave: its drafts stay.
	guardUnsaved(
		() => dirty,
		(to) => to.kind === 'settings'
	);

	// The sidebar marks the sections holding unsaved edits, so that none hide behind another.
	$effect(() => settingsDirty.report({ ...dirtyBy }));

	// Ctrl/Cmd+S saves the form owning the focus, else the only dirty one, showing its section;
	// ambiguity saves nothing.
	function saveFocused() {
		const formOf = (key: SettingsSection) =>
			container?.querySelector<HTMLFormElement>(`[data-settings-panel="${key}"] form`) ?? null;
		const active = document.activeElement;
		const focused = SETTINGS_SECTIONS.find((key) => active && formOf(key)?.contains(active));
		const dirtyKeys = SETTINGS_SECTIONS.filter((key) => dirtyBy[key]);
		const target = focused ?? (dirtyKeys.length === 1 ? dirtyKeys[0] : null);
		if (!target) return;
		showSection(target);
		formOf(target)?.requestSubmit();
	}
</script>

<div bind:this={container} use:shortcut={{ key: 's', handler: saveFocused }}>
	<PageHeader title={t(SECTION_LABELS[page])} description={help} />

	{#if loader.error}
		<ErrorBanner error={loader.error} onretry={loader.load} />
	{:else if stored}
		<WebUISection stored={stored.web} shown={section === 'web-ui'} bind:dirty={dirtyBy['web-ui']} />
		{#key [sharedLanguage?.setting, sharedLanguage?.system].join()}
			<LanguageSection
				stored={sharedLanguage}
				shown={section === 'language'}
				bind:dirty={dirtyBy.language}
			/>
		{/key}
		{#key [sharedStartup?.supported, sharedStartup?.enabled].join()}
			<StartupSection
				stored={sharedStartup}
				shown={section === 'startup'}
				bind:dirty={dirtyBy.startup}
			/>
		{/key}
		<IPSection
			stored={stored.ip}
			defaults={stored.defaults.ip}
			shown={section === 'ip'}
			bind:dirty={dirtyBy.ip}
			bind:family={keptFamily}
		/>
		<NoProxySection
			stored={stored.noProxy}
			shown={section === 'no-proxy'}
			bind:dirty={dirtyBy['no-proxy']}
		/>
		<SystemProxySection
			stored={stored.systemProxy}
			shown={section === 'system-proxy'}
			bind:dirty={dirtyBy['system-proxy']}
		/>
		<UDPSection
			stored={stored.udp}
			defaults={stored.defaults.udp}
			family={keptFamily}
			shown={section === 'udp'}
			bind:dirty={dirtyBy.udp}
		/>
		<DNSSection
			stored={stored.dns}
			proxyRules={stored.proxyRules}
			sourceDefaults={hostsDefaults}
			family={keptFamily}
			shown={section === 'dns'}
			bind:dirty={dirtyBy.dns}
			onsaved={(dns) => {
				dnsNames = groupNames(dns);
				dnsDefault = defaultName(dns);
				dnsRenamed = { ...dns.renamed };
			}}
		/>
		<FakeIPSection
			stored={stored.fakeIP}
			defaults={stored.defaults.fake_ip}
			family={keptFamily}
			shown={section === 'fake-ip'}
			bind:dirty={dirtyBy['fake-ip']}
		/>
		{#key [captureVersion, shareVersion].join()}
			<TransparentSection
				stored={captureShare ?? stored.captureShare}
				shown={page === 'transparent-proxy'}
				bind:dirty={dirtyBy['transparent-proxy']}
				onsaved={() => void refreshCapture()}
			/>
		{/key}
		{#key captureVersion}
			<TUNSection
				stored={captureStored?.tun ?? stored.tun}
				defaults={captureStored?.defaults.tun ?? stored.defaults.tun}
				{dnsNames}
				{dnsDefault}
				{dnsRenamed}
				family={keptFamily}
				shown={page === 'transparent-proxy'}
				bind:dirty={dirtyBy.tun}
				onsaved={() => void refreshShare()}
			/>
			<TPROXYSection
				stored={captureStored?.tproxy ?? stored.tproxy}
				defaults={captureStored?.defaults.tproxy ?? stored.defaults.tproxy}
				{dnsNames}
				{dnsDefault}
				{dnsRenamed}
				family={keptFamily}
				shown={page === 'transparent-proxy'}
				bind:dirty={dirtyBy.tproxy}
				onsaved={() => void refreshShare()}
			/>
		{/key}
		<CompatibilitySection
			stored={stored.compatibility}
			shown={section === 'compatibility'}
			bind:dirty={dirtyBy.compatibility}
		/>
		<IPLocationSection
			stored={stored.ipLocation}
			sources={stored.sources}
			proxyRules={stored.proxyRules}
			downloadDefault={defaultSettings.download_rule ?? ''}
			shown={section === 'ip-location'}
			bind:dirty={dirtyBy['ip-location']}
		/>
		<DefaultsSection
			stored={stored.defaultSettings}
			proxyRules={stored.proxyRules}
			shown={section === 'defaults'}
			bind:dirty={dirtyBy.defaults}
			onsaved={(saved) => (defaultSettings = saved)}
		/>
		<AuthorizationSection
			stored={stored.privileged}
			shown={section === 'authorization'}
			bind:dirty={dirtyBy.authorization}
		/>
	{:else}
		{#snippet fieldSkeleton(height: string)}
			<div class="min-w-0">
				<Skeleton class="mb-1.5 h-3 w-20" />
				<Skeleton class="w-full rounded-md {height}" />
			</div>
		{/snippet}
		<div aria-busy="true">
			<span class="sr-only">{t('loading')}</span>
			<div class="band pt-0">
				<Skeleton class="mb-3 h-5 w-20" />
				<div class="grid gap-4 sm:grid-cols-2">
					{@render fieldSkeleton('h-8')}
					{@render fieldSkeleton('h-8')}
				</div>
			</div>
		</div>
	{/if}
</div>
