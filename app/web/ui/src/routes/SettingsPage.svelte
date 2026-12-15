<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { shortcut } from '../lib/actions/shortcut';
	import { ApiError, configsApi, errorMessage, geoApi, isAborted } from '../lib/api';
	import { busy } from '../lib/busy.svelte';
	import Banner from '../lib/components/ui/Banner.svelte';
	import Button from '../lib/components/ui/Button.svelte';
	import Field from '../lib/components/ui/Field.svelte';
	import FormActions from '../lib/components/ui/FormActions.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import Skeleton from '../lib/components/ui/Skeleton.svelte';
	import { sourceGroups, UPDATE_INTERVALS } from '../lib/geo';
	import { geo } from '../lib/geo.svelte';
	import { t, type MessageKey } from '../lib/i18n.svelte';
	import { moved } from '../lib/moved.svelte';
	import { router } from '../lib/router.svelte';
	import {
		parsePort,
		reachableAddress,
		readLines,
		writeFailure,
		type WriteFailure
	} from '../lib/settings';
	import { isForward } from '../lib/rule';
	import { status } from '../lib/status.svelte';
	import { toasts } from '../lib/toast.svelte';
	import {
		readUDP,
		udpChanged,
		udpDraftFrom,
		udpSnapshot,
		type UDPDraft,
		type UDPErrors
	} from '../lib/udpSettings';
	import {
		list,
		type Address,
		type Defaults,
		type GeoDatabaseStatus,
		type GeoSources,
		type IPLocation,
		type NoProxy,
		type Rule,
		type UDP
	} from '../lib/types';

	// Four resources, four forms: saving one never touches another's draft or dirty state. The UDP
	// form shows the defaults in unset fields and saves only what differs.

	interface AddressDraft {
		host: string;
		port: string;
	}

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

	interface BypassDraft {
		list: string;
		from_env: string;
		from_file: string;
	}

	let address = $state<AddressDraft>({ host: '', port: '' });
	let addressBaseline = $state('');
	let bypass = $state<BypassDraft>({ list: '', from_env: '', from_file: '' });
	let bypassBaseline = $state('');
	let defaults = $state.raw<Defaults>({ udp: {} });
	let ip = $state<IPLocationDraft>({
		enabled: true,
		resolveProxyHosts: true,
		resolveDomains: true,
		country: '',
		asn: '',
		interval: '',
		downloadRule: ''
	});
	let ipBaseline = $state('');
	let sources = $state.raw<GeoSources | null>(null);
	// Proxy rules, which can download the databases.
	let proxyRules = $state.raw<string[]>([]);
	let database = $state.raw<GeoDatabaseStatus | null>(null);
	let udp = $state<UDPDraft>(udpDraftFrom(null));
	let udpBaseline = $state('');
	let udpErrors = $state<UDPErrors>({});
	let savingUDP = $state(false);
	let udpFailure = $state<WriteFailure | null>(null);
	let udpForm = $state<HTMLFormElement | null>(null);
	let ready = $state(false);
	let loading = $state(false);
	let loadError = $state.raw<unknown>(null);
	let portInvalid = $state(false);
	let savingAddress = $state(false);
	let savingBypass = $state(false);
	let savingIP = $state(false);
	let ipFailure = $state<WriteFailure | null>(null);
	let ipForm = $state<HTMLFormElement | null>(null);
	let addressFailure = $state<WriteFailure | null>(null);
	let bypassFailure = $state<WriteFailure | null>(null);
	let addressForm = $state<HTMLFormElement | null>(null);
	let bypassForm = $state<HTMLFormElement | null>(null);
	let controller: AbortController | null = null;

	const addressSnapshot = (draft: AddressDraft) =>
		JSON.stringify({ host: draft.host.trim(), port: draft.port.trim() });
	const readBypass = (draft: BypassDraft): NoProxy => ({
		list: readLines(draft.list),
		from_env: readLines(draft.from_env),
		from_file: readLines(draft.from_file)
	});
	const bypassSnapshot = (draft: BypassDraft) => JSON.stringify(readBypass(draft));
	const DATABASE_POLL_MS = 3_000;
	// Defaults are saved as empty fields, so the config keeps following them.
	const readIP = (draft: IPLocationDraft): IPLocation => {
		const body: IPLocation = {};
		if (!draft.enabled) body.disabled = true;
		if (draft.country && draft.country !== sources?.default_country)
			body.country_source = draft.country;
		if (draft.asn && draft.asn !== sources?.default_asn) body.asn_source = draft.asn;
		if (draft.interval) body.update_interval = draft.interval;
		if (draft.downloadRule) body.download_rule = draft.downloadRule;
		if (!draft.resolveProxyHosts) body.resolve_proxy_hosts = false;
		if (!draft.resolveDomains) body.resolve_domains = false;
		return body;
	};
	const ipSnapshot = (draft: IPLocationDraft) => JSON.stringify(readIP(draft));

	// A saved interval outside the offered ones stays selectable.
	const intervals = $derived(
		UPDATE_INTERVALS.includes(ip.interval as (typeof UPDATE_INTERVALS)[number])
			? [...UPDATE_INTERVALS]
			: [...UPDATE_INTERVALS, ip.interval]
	);
	const intervalLabel = (value: string) =>
		(UPDATE_INTERVALS as readonly string[]).includes(value)
			? t(('interval.' + value) as MessageKey)
			: value;
	// A saved source the server no longer lists stays selectable, so it is not silently replaced.
	const withCurrent = (names: string[], current: string) =>
		current && !names.includes(current) ? [current, ...names] : names;
	const countryGroups = $derived(sourceGroups(withCurrent(list(sources?.country), ip.country)));
	const asnGroups = $derived(sourceGroups(withCurrent(list(sources?.asn), ip.asn)));
	const downloadRules = $derived(withCurrent(proxyRules, ip.downloadRule));

	const addressDirty = $derived(ready && addressSnapshot(address) !== addressBaseline);
	const bypassDirty = $derived(ready && bypassSnapshot(bypass) !== bypassBaseline);
	const ipDirty = $derived(ready && ipSnapshot(ip) !== ipBaseline);
	const udpDirty = $derived(ready && udpSnapshot(udp, defaults.udp) !== udpBaseline);
	const dirty = $derived(addressDirty || bypassDirty || udpDirty || ipDirty);
	const udpMods = $derived(udpChanged(udp, defaults.udp));

	// Reset puts a field's default back and clears the errors of the form.
	function resetUDP(key: keyof UDPDraft) {
		udp = { ...udp, [key]: udpDraftFrom(null, defaults.udp)[key] };
		udpErrors = {};
	}

	function adopt(
		web: Address,
		noProxy: NoProxy,
		storedUDP: UDP,
		stored: Defaults,
		ipLocation: IPLocation,
		geoSources: GeoSources,
		rules: Rule[]
	) {
		defaults = stored;
		address = { host: web.host ?? '', port: String(web.port ?? 0) };
		addressBaseline = addressSnapshot(address);
		bypass = {
			list: list(noProxy.list).join('\n'),
			from_env: list(noProxy.from_env).join('\n'),
			from_file: list(noProxy.from_file).join('\n')
		};
		bypassBaseline = bypassSnapshot(bypass);
		udp = udpDraftFrom(storedUDP, defaults.udp);
		udpBaseline = udpSnapshot(udp, defaults.udp);
		sources = geoSources;
		proxyRules = rules.filter((rule) => !isForward(rule)).map((rule) => rule.name);
		ip = {
			enabled: !ipLocation.disabled,
			resolveProxyHosts: ipLocation.resolve_proxy_hosts !== false,
			resolveDomains: ipLocation.resolve_domains !== false,
			country: ipLocation.country_source || geoSources.default_country,
			asn: ipLocation.asn_source || geoSources.default_asn,
			interval: ipLocation.update_interval ?? '',
			downloadRule: ipLocation.download_rule ?? ''
		};
		ipBaseline = ipSnapshot(ip);
		ready = true;
	}

	function load() {
		controller?.abort();
		const own = new AbortController();
		controller = own;
		loading = true;
		loadError = null;
		Promise.all([
			configsApi.getWebUI(own.signal),
			configsApi.getNoProxy(own.signal),
			configsApi.getUDP(own.signal),
			configsApi.getDefaults(own.signal),
			configsApi.getIPLocation(own.signal),
			geoApi.sources(own.signal),
			configsApi.listRules(own.signal)
		])
			.then(
				([web, noProxy, storedUDP, storedDefaults, ipLocation, geoSources, rules]) => {
					if (controller === own)
						adopt(web, noProxy, storedUDP, storedDefaults, ipLocation, geoSources, list(rules));
				},
				(reason: unknown) => {
					if (controller === own && !isAborted(reason)) loadError = reason;
				}
			)
			.finally(() => {
				if (controller !== own) return;
				controller = null;
				loading = false;
			});
	}

	// The databases download on the first lookup; their state is polled while the page is open.
	function pollDatabase(signal: AbortSignal) {
		geoApi.status(signal).then(
			(status) => {
				if (!signal.aborted) database = status;
			},
			() => {}
		);
	}

	onMount(() => {
		load();
		const unregister = router.registerLeaveGuard(() => dirty);
		const polling = new AbortController();
		pollDatabase(polling.signal);
		const timer = setInterval(() => pollDatabase(polling.signal), DATABASE_POLL_MS);
		return () => {
			clearInterval(timer);
			polling.abort();
			unregister();
			controller?.abort();
			controller = null;
		};
	});

	$effect(() => {
		if (!dirty) return;
		const warn = (event: BeforeUnloadEvent) => {
			event.preventDefault();
			event.returnValue = '';
		};
		window.addEventListener('beforeunload', warn);
		return () => window.removeEventListener('beforeunload', warn);
	});

	async function saveAddress() {
		if (!ready || busy.value || loading) return;
		const port = parsePort(address.port);
		if (port === null) {
			portInvalid = true;
			await tick();
			addressForm?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
			return;
		}
		addressFailure = null;
		const body: Address = { host: address.host.trim(), port };
		const candidate = reachableAddress(body, location.hostname);
		moved.beginWrite();
		let applied = true;
		savingAddress = true;
		try {
			await busy.run(() => configsApi.updateWebUI(body));
		} catch (reason) {
			savingAddress = false;
			if (reason instanceof ApiError && reason.unreachable) {
				if (!moved.uncertain(candidate)) addressFailure = writeFailure(reason);
				return;
			}
			if (!(reason instanceof ApiError && reason.saved)) {
				addressFailure = writeFailure(reason);
				return;
			}
			applied = false;
			toasts.warning(errorMessage(reason));
		}
		savingAddress = false;
		addressBaseline = addressSnapshot(address);
		if (applied) toasts.success(t('saved'));
		await moved.afterWrite(candidate, applied);
	}

	async function saveBypass() {
		if (!ready || busy.value || loading) return;
		bypassFailure = null;
		const body = readBypass(bypass);
		let applied = true;
		savingBypass = true;
		try {
			await busy.run(() => configsApi.updateNoProxy(body));
		} catch (reason) {
			savingBypass = false;
			if (!(reason instanceof ApiError && reason.saved)) {
				bypassFailure = writeFailure(reason);
				return;
			}
			applied = false;
			toasts.warning(errorMessage(reason));
		}
		savingBypass = false;
		bypassBaseline = bypassSnapshot(bypass);
		if (applied) toasts.success(t('saved'));
		void status.refresh();
	}

	// writeSection saves one global section with put; once saved, applied or not, rebaseline marks the form clean.
	async function writeSection(
		put: () => Promise<unknown>,
		setSaving: (saving: boolean) => void,
		setFailure: (failure: WriteFailure | null) => void,
		rebaseline: () => void
	) {
		setFailure(null);
		let applied = true;
		setSaving(true);
		try {
			await busy.run(put);
		} catch (reason) {
			setSaving(false);
			if (!(reason instanceof ApiError && reason.saved)) {
				setFailure(writeFailure(reason));
				return;
			}
			applied = false;
			toasts.warning(errorMessage(reason));
		}
		setSaving(false);
		rebaseline();
		if (applied) toasts.success(t('saved'));
		void status.refresh();
	}

	// focusInvalid focuses the first invalid control of form once the errors just marked render.
	async function focusInvalid(form: HTMLElement | null) {
		await tick();
		form?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
	}

	async function saveUDP() {
		if (!ready || busy.value || loading) return;
		const result = readUDP(udp, defaults.udp);
		if (!result.ok) {
			udpErrors = result.errors;
			await focusInvalid(udpForm);
			return;
		}
		await writeSection(
			() => configsApi.updateUDP(result.udp),
			(saving) => (savingUDP = saving),
			(failure) => (udpFailure = failure),
			() => (udpBaseline = udpSnapshot(udp, defaults.udp))
		);
	}

	async function saveIP() {
		if (!ready || busy.value || loading) return;
		ipFailure = null;
		const body = readIP(ip);
		let applied = true;
		savingIP = true;
		try {
			await busy.run(() => configsApi.updateIPLocation(body));
		} catch (reason) {
			savingIP = false;
			if (!(reason instanceof ApiError && reason.saved)) {
				ipFailure = writeFailure(reason);
				return;
			}
			applied = false;
			toasts.warning(errorMessage(reason));
		}
		savingIP = false;
		ipBaseline = ipSnapshot(ip);
		// Answers from the previous databases, or from while it was off, no longer hold.
		geo.reset();
		if (applied) toasts.success(t('saved'));
		void status.refresh();
	}

	// Ctrl/Cmd+S saves the form owning the focus, else the only dirty one; ambiguity saves nothing.
	function saveFocused() {
		const active = document.activeElement;
		const forms: [HTMLFormElement | null, boolean][] = [
			[addressForm, addressDirty],
			[bypassForm, bypassDirty],
			[udpForm, udpDirty],
			[ipForm, ipDirty]
		];
		const focused = forms.find(([form]) => form && active && form.contains(active))?.[0];
		const dirtyForms = forms.filter(([form, isDirty]) => form && isDirty);
		const target = focused ?? (dirtyForms.length === 1 ? dirtyForms[0][0] : null);
		target?.requestSubmit();
	}
</script>

<div use:shortcut={{ key: 's', handler: saveFocused }}>
	<PageHeader title={t('page.settings')} description={null} />

	{#if loadError}
		<Banner kind="error" title={errorMessage(loadError)} message={null}>
			<Button variant="secondary" onclick={load}>{t('retry')}</Button>
		</Banner>
	{:else if ready}
		<form
			bind:this={addressForm}
			novalidate
			autocomplete="off"
			aria-labelledby="web-ui-heading"
			aria-busy={busy.value}
			onsubmit={(event) => {
				event.preventDefault();
				void saveAddress();
			}}
		>
			<fieldset class="band pt-0" disabled={busy.value}>
				<legend id="web-ui-heading" class="band-title">{t('webUI')}</legend>
				{#if addressFailure}
					<Banner kind="error" title={addressFailure.title} message={addressFailure.message} />
				{/if}
				<div class="grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
					<Field id="web-ui-host" label={t('host')} hint={t('webUIHint')}>
						{#snippet children({ describedBy })}
							<input
								id="web-ui-host"
								class="input font-mono text-[13px]"
								type="text"
								bind:value={address.host}
								placeholder="127.0.0.1"
								aria-describedby={describedBy}
								spellcheck="false"
							/>
						{/snippet}
					</Field>
					<Field id="web-ui-port" label={t('port')} error={portInvalid ? t('invalidPort') : null}>
						{#snippet children({ describedBy, invalid })}
							<input
								id="web-ui-port"
								class="input font-mono text-[13px]"
								type="text"
								inputmode="numeric"
								bind:value={address.port}
								oninput={() => (portInvalid = false)}
								required
								aria-invalid={invalid || undefined}
								aria-describedby={describedBy}
							/>
						{/snippet}
					</Field>
				</div>
				<FormActions dirty={addressDirty} disabled={busy.value} saving={savingAddress} />
			</fieldset>
		</form>

		<form
			bind:this={bypassForm}
			novalidate
			autocomplete="off"
			aria-labelledby="no-proxy-heading"
			aria-busy={busy.value}
			onsubmit={(event) => {
				event.preventDefault();
				void saveBypass();
			}}
		>
			<fieldset class="band" disabled={busy.value}>
				<legend id="no-proxy-heading" class="band-title">{t('noProxy')}</legend>
				{#if bypassFailure}
					<Banner kind="error" title={bypassFailure.title} message={bypassFailure.message} />
				{/if}
				<div class="grid gap-4 md:grid-cols-3">
					<Field id="no-proxy-list" label={t('hostsCIDRs')} hint={t('listHint')}>
						{#snippet children({ describedBy })}
							<textarea
								id="no-proxy-list"
								class="textarea font-mono text-[13px]"
								rows="8"
								bind:value={bypass.list}
								aria-describedby={describedBy}
								spellcheck="false"></textarea>
						{/snippet}
					</Field>
					<Field id="no-proxy-env" label={t('fromEnv')} hint={t('envHint')}>
						{#snippet children({ describedBy })}
							<textarea
								id="no-proxy-env"
								class="textarea font-mono text-[13px]"
								rows="8"
								bind:value={bypass.from_env}
								aria-describedby={describedBy}
								spellcheck="false"></textarea>
						{/snippet}
					</Field>
					<Field id="no-proxy-files" label={t('fromFiles')} hint={t('filesHint')}>
						{#snippet children({ describedBy })}
							<textarea
								id="no-proxy-files"
								class="textarea font-mono text-[13px]"
								rows="8"
								bind:value={bypass.from_file}
								aria-describedby={describedBy}
								spellcheck="false"></textarea>
						{/snippet}
					</Field>
				</div>
				<FormActions dirty={bypassDirty} disabled={busy.value} saving={savingBypass} />
			</fieldset>
		</form>

		<form
			bind:this={udpForm}
			novalidate
			autocomplete="off"
			aria-labelledby="udp-heading"
			aria-describedby="udp-scope"
			aria-busy={busy.value}
			onsubmit={(event) => {
				event.preventDefault();
				void saveUDP();
			}}
		>
			<fieldset class="band" disabled={busy.value}>
				<legend id="udp-heading" class="band-title">{t('udp')}</legend>
				<p id="udp-scope" class="-mt-1 mb-3 text-xs text-fg-muted">{t('udpScope')}</p>
				{#if udpFailure}
					<Banner kind="error" title={udpFailure.title} message={udpFailure.message} />
				{/if}
				<div class="grid items-start gap-4 sm:grid-cols-3">
					<Field
						id="udp-mode"
						changed={udpMods.mode}
						onreset={() => resetUDP('mode')}
						label={t('udpMode')}
						help={t('udpModeHelp')}
					>
						{#snippet children({ describedBy })}
							<select
								id="udp-mode"
								class="input"
								bind:value={udp.mode}
								aria-describedby={describedBy}
							>
								<option value="">{t('optionDefault')}</option>
								<option value="proxy">{t('udpMode.proxy')}</option>
								<option value="direct">{t('udpMode.direct')}</option>
								<option value="block">{t('udpMode.block')}</option>
							</select>
						{/snippet}
					</Field>
					<Field
						id="udp-nat"
						changed={udpMods.nat}
						onreset={() => resetUDP('nat')}
						label={t('udpNat')}
						help={t('udpNatHelp')}
					>
						{#snippet children({ describedBy })}
							<select
								id="udp-nat"
								class="input"
								bind:value={udp.nat}
								aria-describedby={describedBy}
							>
								<option value="">{t('udpNat.auto')}</option>
								<option value="full-cone">{t('udpNat.fullCone')}</option>
								<option value="symmetric">{t('udpNat.symmetric')}</option>
							</select>
						{/snippet}
					</Field>
					<Field
						id="udp-idle"
						changed={udpMods.idle}
						onreset={() => resetUDP('idle')}
						label={t('udpIdle')}
						help={t('udpIdleHelp')}
						error={udpErrors.udpIdle ? t(udpErrors.udpIdle) : null}
					>
						{#snippet children({ describedBy, invalid })}
							<input
								id="udp-idle"
								class="input font-mono text-[13px]"
								type="text"
								inputmode="numeric"
								bind:value={udp.idle}
								oninput={() => (udpErrors.udpIdle = undefined)}
								aria-invalid={invalid || undefined}
								aria-describedby={describedBy}
							/>
						{/snippet}
					</Field>
				</div>
				<FormActions dirty={udpDirty} disabled={busy.value} saving={savingUDP} />
			</fieldset>
		</form>

		<form
			bind:this={ipForm}
			novalidate
			autocomplete="off"
			aria-labelledby="ip-location-heading"
			aria-busy={busy.value}
			onsubmit={(event) => {
				event.preventDefault();
				void saveIP();
			}}
		>
			<fieldset class="band" disabled={busy.value} data-ip-location>
				<legend id="ip-location-heading" class="band-title">{t('ipLocation')}</legend>
				{#if ipFailure}
					<Banner kind="error" title={ipFailure.title} message={ipFailure.message} />
				{/if}
				<p class="mb-3 max-w-prose text-[13px] text-fg-muted">
					{t('ipLocationHint')}
					{#if sources?.cache_dir}
						<span class="block font-mono [overflow-wrap:anywhere]" data-cache-dir>
							{t('ipLocationCacheDir', { dir: sources.cache_dir })}
						</span>
					{/if}
					{#if database && database.state !== 'disabled'}
						<span
							class="block [overflow-wrap:anywhere] {database.state === 'failed'
								? 'text-danger'
								: ''}"
							role="status"
							data-database-state={database.state}
						>
							{t(`databaseState.${database.state}`)}{database.error ? ': ' + database.error : ''}
						</span>
					{/if}
				</p>
				<label class="mb-3 inline-flex h-8 items-center gap-2 text-sm">
					<input
						type="checkbox"
						role="switch"
						class="size-4 accent-accent"
						bind:checked={ip.enabled}
					/>
					{t('ipLocationEnabled')}
				</label>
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
				<div class="mb-3">
					<label class="inline-flex min-h-8 items-center gap-2 text-sm">
						<input
							type="checkbox"
							role="switch"
							class="size-4 accent-accent"
							bind:checked={ip.resolveDomains}
							disabled={!ip.enabled}
							aria-describedby="ip-location-resolve-hint"
						/>
						{t('resolveDomains')}
					</label>
					<p id="ip-location-resolve-hint" class="ml-6 max-w-prose text-xs text-fg-muted">
						{t('resolveDomainsHint')}
					</p>
				</div>
				<div class="mb-3">
					<label class="inline-flex min-h-8 items-center gap-2 text-sm">
						<input
							type="checkbox"
							role="switch"
							class="size-4 accent-accent"
							checked={ip.resolveDomains || ip.resolveProxyHosts}
							onchange={(event) => (ip.resolveProxyHosts = event.currentTarget.checked)}
							disabled={!ip.enabled || ip.resolveDomains}
							aria-describedby="ip-location-proxy-hint"
						/>
						{t('resolveProxyHosts')}
					</label>
					<p id="ip-location-proxy-hint" class="ml-6 max-w-prose text-xs text-fg-muted">
						{ip.resolveDomains ? t('resolveProxyHostsIncluded') : t('resolveProxyHostsHint')}
					</p>
				</div>
				<div class="grid gap-4 md:grid-cols-2">
					<Field id="ip-location-country" label={t('countrySource')}>
						{#snippet children({ describedBy })}
							<select
								id="ip-location-country"
								class="input font-mono text-[13px]"
								bind:value={ip.country}
								disabled={!ip.enabled}
								aria-describedby={describedBy}
							>
								{@render sourceOptions(countryGroups, sources?.default_country ?? '')}
							</select>
						{/snippet}
					</Field>
					<Field id="ip-location-asn" label={t('asnSource')}>
						{#snippet children({ describedBy })}
							<select
								id="ip-location-asn"
								class="input font-mono text-[13px]"
								bind:value={ip.asn}
								disabled={!ip.enabled}
								aria-describedby={describedBy}
							>
								{@render sourceOptions(asnGroups, sources?.default_asn ?? '')}
							</select>
						{/snippet}
					</Field>
					<Field id="ip-location-interval" label={t('updateInterval')}>
						{#snippet children({ describedBy })}
							<select
								id="ip-location-interval"
								class="input"
								bind:value={ip.interval}
								disabled={!ip.enabled}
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
					>
						{#snippet children({ describedBy })}
							<select
								id="ip-location-download"
								class="input"
								bind:value={ip.downloadRule}
								disabled={!ip.enabled}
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
				<FormActions dirty={ipDirty} disabled={busy.value} saving={savingIP} />
			</fieldset>
		</form>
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
				<div class="grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
					{@render fieldSkeleton('h-8')}
					{@render fieldSkeleton('h-8')}
				</div>
			</div>
			<div class="band">
				<Skeleton class="mb-3 h-5 w-20" />
				<div class="grid gap-4 md:grid-cols-3">
					{@render fieldSkeleton('h-44')}
					{@render fieldSkeleton('h-44')}
					{@render fieldSkeleton('h-44')}
				</div>
			</div>
			<div class="band">
				<Skeleton class="mb-3 h-5 w-20" />
				<div class="grid gap-4 sm:grid-cols-3">
					{@render fieldSkeleton('h-8')}
					{@render fieldSkeleton('h-8')}
					{@render fieldSkeleton('h-8')}
				</div>
			</div>
			<div class="band">
				<Skeleton class="mb-3 h-5 w-20" />
				<div class="grid gap-4 md:grid-cols-3">
					{@render fieldSkeleton('h-8')}
					{@render fieldSkeleton('h-8')}
					{@render fieldSkeleton('h-8')}
				</div>
			</div>
		</div>
	{/if}
</div>
