<script lang="ts">
	import { onMount } from 'svelte';
	import { shortcut } from '../lib/actions/shortcut';
	import { configsApi, errorMessage, geoApi, isAborted, privilegedApi } from '../lib/api';
	import Banner from '../lib/components/ui/Banner.svelte';
	import Button from '../lib/components/ui/Button.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import Skeleton from '../lib/components/ui/Skeleton.svelte';
	import { t } from '../lib/i18n.svelte';
	import { ipDraftFrom, type IPDraft } from '../lib/ipSettings';
	import { router } from '../lib/router.svelte';
	import { SETTINGS_SECTIONS, type SettingsSection } from '../lib/routes';
	import { isForward } from '../lib/rule';
	import { SECTION_LABELS, settingsDirty } from '../lib/settingsSections.svelte';
	import {
		list,
		type Address,
		type Defaults,
		type DNS,
		type GeoSources,
		type IP,
		type IPLocation,
		type NoProxy,
		type PrivilegedStatus,
		type TPROXY,
		type TUN,
		type UDP
	} from '../lib/types';
	import AuthorizationSection from './settings/AuthorizationSection.svelte';
	import DNSSection from './settings/DNSSection.svelte';
	import IPLocationSection from './settings/IPLocationSection.svelte';
	import IPSection from './settings/IPSection.svelte';
	import NoProxySection from './settings/NoProxySection.svelte';
	import { showSection } from './settings/save';
	import TPROXYSection from './settings/TPROXYSection.svelte';
	import TUNSection from './settings/TUNSection.svelte';
	import UDPSection from './settings/UDPSection.svelte';
	import WebUISection from './settings/WebUISection.svelte';

	// Nine resources, nine sections, each a form of its own with an address of its own: saving
	// one never touches another's draft or dirty state. Every section stays mounted while the page
	// is open, so moving between them keeps their drafts. The IP, UDP, DNS, TUN and TPROXY forms
	// show the defaults in unset fields and save only what differs.

	interface Stored {
		web: Address;
		noProxy: NoProxy;
		ip: IP;
		udp: UDP;
		dns: DNS;
		tun: TUN;
		tproxy: TPROXY;
		defaults: Defaults;
		ipLocation: IPLocation;
		sources: GeoSources;
		privileged: PrivilegedStatus;
		proxyRules: string[];
	}

	let stored = $state.raw<Stored | null>(null);
	let loadError = $state.raw<unknown>(null);
	let controller: AbortController | null = null;
	// Which sections hold unsaved edits, as each section reports them.
	let dirtyBy = $state(
		Object.fromEntries(SETTINGS_SECTIONS.map((key) => [key, false])) as Record<
			SettingsSection,
			boolean
		>
	);
	// The family the saved IP settings keep, which UDP, DNS, TUN and TPROXY follow; '' keeps both.
	let keptFamily = $state<IPDraft['family']>('');
	let container = $state<HTMLElement | null>(null);

	const section = $derived<SettingsSection>(router.route.section || 'web-ui');
	const dirty = $derived(SETTINGS_SECTIONS.some((key) => dirtyBy[key]));
	// Each section is a page of its own: its explanation goes behind the header's question mark.
	const sectionHelp = $derived<Record<SettingsSection, string | null>>({
		'web-ui': null,
		ip: t('ipIntro'),
		'no-proxy': t('noProxyIntro'),
		udp: t('udpScope'),
		dns: t('dnsScope'),
		tun: t('captureIntro') + ' ' + t('tunScope'),
		tproxy: t('captureIntro') + ' ' + t('tproxyScope'),
		'ip-location':
			t('ipLocationHint') +
			(stored?.sources.cache_dir
				? ' ' + t('ipLocationCacheDir', { dir: stored.sources.cache_dir })
				: ''),
		authorization: t('authorizationIntro')
	});

	function load() {
		controller?.abort();
		const own = new AbortController();
		controller = own;
		loadError = null;
		const { signal } = own;
		Promise.all([
			configsApi.getWebUI(signal),
			configsApi.getNoProxy(signal),
			configsApi.getIP(signal),
			configsApi.getUDP(signal),
			configsApi.getDNS(signal),
			configsApi.getTUN(signal),
			configsApi.getTPROXY(signal),
			configsApi.getDefaults(signal),
			configsApi.getIPLocation(signal),
			geoApi.sources(signal),
			privilegedApi.get(signal),
			configsApi.listRules(signal)
		])
			.then(
				([
					web,
					noProxy,
					ip,
					udp,
					dns,
					tun,
					tproxy,
					defaults,
					ipLocation,
					sources,
					privileged,
					rules
				]) => {
					if (controller !== own) return;
					keptFamily = ipDraftFrom(ip, defaults.ip).family;
					stored = {
						web,
						noProxy,
						ip,
						udp,
						dns,
						tun,
						tproxy,
						defaults,
						ipLocation,
						sources,
						privileged,
						proxyRules: list(rules)
							.filter((rule) => !isForward(rule))
							.map((rule) => rule.name)
					};
				},
				(reason: unknown) => {
					if (controller === own && !isAborted(reason)) loadError = reason;
				}
			)
			.finally(() => {
				if (controller === own) controller = null;
			});
	}

	onMount(() => {
		load();
		// Another section of this page is no leave: its drafts stay.
		const unregister = router.registerLeaveGuard((to) => to.kind !== 'settings' && dirty);
		return () => {
			unregister();
			controller?.abort();
			controller = null;
			settingsDirty.clear();
		};
	});

	// The sidebar marks the sections holding unsaved edits, so that none hide behind another.
	$effect(() => settingsDirty.report({ ...dirtyBy }));

	$effect(() => {
		if (!dirty) return;
		const warn = (event: BeforeUnloadEvent) => {
			event.preventDefault();
			event.returnValue = '';
		};
		window.addEventListener('beforeunload', warn);
		return () => window.removeEventListener('beforeunload', warn);
	});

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
	<PageHeader title={t(SECTION_LABELS[section])} description={sectionHelp[section]} />

	{#if loadError}
		<Banner kind="error" title={errorMessage(loadError)} message={null}>
			<Button variant="secondary" onclick={load}>{t('retry')}</Button>
		</Banner>
	{:else if stored}
		<WebUISection stored={stored.web} shown={section === 'web-ui'} bind:dirty={dirtyBy['web-ui']} />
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
		<UDPSection
			stored={stored.udp}
			defaults={stored.defaults.udp}
			family={keptFamily}
			shown={section === 'udp'}
			bind:dirty={dirtyBy.udp}
		/>
		<DNSSection
			stored={stored.dns}
			defaults={stored.defaults.dns}
			proxyRules={stored.proxyRules}
			family={keptFamily}
			shown={section === 'dns'}
			bind:dirty={dirtyBy.dns}
		/>
		<TUNSection
			stored={stored.tun}
			defaults={stored.defaults.tun}
			family={keptFamily}
			shown={section === 'tun'}
			bind:dirty={dirtyBy.tun}
		/>
		<TPROXYSection
			stored={stored.tproxy}
			defaults={stored.defaults.tproxy}
			family={keptFamily}
			shown={section === 'tproxy'}
			bind:dirty={dirtyBy.tproxy}
		/>
		<IPLocationSection
			stored={stored.ipLocation}
			sources={stored.sources}
			proxyRules={stored.proxyRules}
			shown={section === 'ip-location'}
			bind:dirty={dirtyBy['ip-location']}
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
