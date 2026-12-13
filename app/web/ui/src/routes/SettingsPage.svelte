<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { shortcut } from '../lib/actions/shortcut';
	import { ApiError, configsApi, errorMessage, isAborted } from '../lib/api';
	import { busy } from '../lib/busy.svelte';
	import Banner from '../lib/components/ui/Banner.svelte';
	import Button from '../lib/components/ui/Button.svelte';
	import Field from '../lib/components/ui/Field.svelte';
	import FormActions from '../lib/components/ui/FormActions.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import Skeleton from '../lib/components/ui/Skeleton.svelte';
	import { t } from '../lib/i18n.svelte';
	import { moved } from '../lib/moved.svelte';
	import { router } from '../lib/router.svelte';
	import {
		parsePort,
		reachableAddress,
		readLines,
		writeFailure,
		type WriteFailure
	} from '../lib/settings';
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
		dnsChanged,
		dnsDraftFrom,
		dnsSnapshot,
		readDNS,
		type DNSDraft,
		type DNSErrors
	} from '../lib/dnsSettings';
	import { ipChanged, ipDraftFrom, ipSnapshot, readIP, type IPDraft } from '../lib/ipSettings';
	import {
		readTPROXY,
		readTUN,
		tproxyChanged,
		tproxyDraftFrom,
		tproxySnapshot,
		tunChanged,
		tunDraftFrom,
		tunSnapshot,
		type TPROXYDraft,
		type TPROXYErrors,
		type TUNDraft,
		type TUNErrors
	} from '../lib/captureSettings';
	import {
		list,
		type Address,
		type Defaults,
		type DNS,
		type IP,
		type NoProxy,
		type TPROXY,
		type TUN,
		type UDP
	} from '../lib/types';

	// Seven resources, seven forms: saving one never touches another's draft or dirty state. The IP,
	// UDP, DNS, TUN and TPROXY forms show the defaults in unset fields and save only what differs.

	interface AddressDraft {
		host: string;
		port: string;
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
	let defaults = $state.raw<Defaults>({ udp: {}, dns: {}, ip: {}, tun: {}, tproxy: {} });
	let ip = $state<IPDraft>(ipDraftFrom(null));
	let ipBaseline = $state('');
	let savingIP = $state(false);
	let ipFailure = $state<WriteFailure | null>(null);
	let ipForm = $state<HTMLFormElement | null>(null);
	let udp = $state<UDPDraft>(udpDraftFrom(null));
	let udpBaseline = $state('');
	let udpErrors = $state<UDPErrors>({});
	let savingUDP = $state(false);
	let udpFailure = $state<WriteFailure | null>(null);
	let udpForm = $state<HTMLFormElement | null>(null);
	let dns = $state<DNSDraft>(dnsDraftFrom(null));
	let dnsBaseline = $state('');
	let dnsErrors = $state<DNSErrors>({});
	let savingDNS = $state(false);
	let dnsFailure = $state<WriteFailure | null>(null);
	let dnsForm = $state<HTMLFormElement | null>(null);
	let tun = $state<TUNDraft>(tunDraftFrom(null));
	let tunBaseline = $state('');
	let tunErrors = $state<TUNErrors>({});
	let savingTUN = $state(false);
	let tunFailure = $state<WriteFailure | null>(null);
	let tunForm = $state<HTMLFormElement | null>(null);
	let tproxy = $state<TPROXYDraft>(tproxyDraftFrom(null));
	let tproxyBaseline = $state('');
	let tproxyErrors = $state<TPROXYErrors>({});
	let savingTPROXY = $state(false);
	let tproxyFailure = $state<WriteFailure | null>(null);
	let tproxyForm = $state<HTMLFormElement | null>(null);
	let ready = $state(false);
	let loading = $state(false);
	let loadError = $state.raw<unknown>(null);
	let portInvalid = $state(false);
	let savingAddress = $state(false);
	let savingBypass = $state(false);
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

	const addressDirty = $derived(ready && addressSnapshot(address) !== addressBaseline);
	const bypassDirty = $derived(ready && bypassSnapshot(bypass) !== bypassBaseline);
	const ipDirty = $derived(ready && ipSnapshot(ip) !== ipBaseline);
	const udpDirty = $derived(ready && udpSnapshot(udp, defaults.udp) !== udpBaseline);
	const dnsDirty = $derived(ready && dnsSnapshot(dns, defaults.dns) !== dnsBaseline);
	const tunDirty = $derived(ready && tunSnapshot(tun, defaults.tun) !== tunBaseline);
	const tproxyDirty = $derived(ready && tproxySnapshot(tproxy, defaults.tproxy) !== tproxyBaseline);
	const dirty = $derived(
		addressDirty || bypassDirty || ipDirty || udpDirty || dnsDirty || tunDirty || tproxyDirty
	);
	const ipMods = $derived(ipChanged(ip, defaults.ip));
	const udpMods = $derived(udpChanged(udp, defaults.udp));
	const dnsMods = $derived(dnsChanged(dns, defaults.dns));
	const tunMods = $derived(tunChanged(tun, defaults.tun));
	const tproxyMods = $derived(tproxyChanged(tproxy, defaults.tproxy));

	// Reset puts a field's default back and clears the errors of the form.
	function resetIP(key: keyof IPDraft) {
		ip = { ...ip, [key]: ipDraftFrom(null, defaults.ip)[key] };
	}
	function resetUDP(key: keyof UDPDraft) {
		udp = { ...udp, [key]: udpDraftFrom(null, defaults.udp)[key] };
		udpErrors = {};
	}
	function resetDNS(key: keyof DNSDraft) {
		dns = { ...dns, [key]: dnsDraftFrom(null, defaults.dns)[key] };
		dnsErrors = {};
	}
	function resetTUN(key: keyof TUNDraft) {
		tun = { ...tun, [key]: tunDraftFrom(null, defaults.tun)[key] };
		tunErrors = {};
	}
	function resetTPROXY(key: keyof TPROXYDraft) {
		tproxy = { ...tproxy, [key]: tproxyDraftFrom(null, defaults.tproxy)[key] };
		tproxyErrors = {};
	}

	// DNS mode udp ignores the server and idle; they keep their drafts but are neither sent nor checked.
	const dnsUDP = $derived(dns.mode === 'udp');

	function adopt(
		web: Address,
		noProxy: NoProxy,
		storedIP: IP,
		storedUDP: UDP,
		storedDNS: DNS,
		storedTUN: TUN,
		storedTPROXY: TPROXY,
		stored: Defaults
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
		ip = ipDraftFrom(storedIP, defaults.ip);
		ipBaseline = ipSnapshot(ip);
		udp = udpDraftFrom(storedUDP, defaults.udp);
		udpBaseline = udpSnapshot(udp, defaults.udp);
		dns = dnsDraftFrom(storedDNS, defaults.dns);
		dnsBaseline = dnsSnapshot(dns, defaults.dns);
		tun = tunDraftFrom(storedTUN, defaults.tun);
		tunBaseline = tunSnapshot(tun, defaults.tun);
		tproxy = tproxyDraftFrom(storedTPROXY, defaults.tproxy);
		tproxyBaseline = tproxySnapshot(tproxy, defaults.tproxy);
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
			configsApi.getIP(own.signal),
			configsApi.getUDP(own.signal),
			configsApi.getDNS(own.signal),
			configsApi.getTUN(own.signal),
			configsApi.getTPROXY(own.signal),
			configsApi.getDefaults(own.signal)
		])
			.then(
				([web, noProxy, storedIP, storedUDP, stored, storedTUN, storedTPROXY, storedDefaults]) => {
					if (controller === own)
						adopt(
							web,
							noProxy,
							storedIP,
							storedUDP,
							stored,
							storedTUN,
							storedTPROXY,
							storedDefaults
						);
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

	onMount(() => {
		load();
		const unregister = router.registerLeaveGuard(() => dirty);
		return () => {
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

	async function saveIP() {
		if (!ready || busy.value || loading) return;
		ipFailure = null;
		let applied = true;
		savingIP = true;
		try {
			await busy.run(() => configsApi.updateIP(readIP(ip, defaults.ip)));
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
		if (applied) toasts.success(t('saved'));
		void status.refresh();
	}

	async function saveUDP() {
		if (!ready || busy.value || loading) return;
		const result = readUDP(udp, defaults.udp);
		if (!result.ok) {
			udpErrors = result.errors;
			await tick();
			udpForm?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
			return;
		}
		udpFailure = null;
		let applied = true;
		savingUDP = true;
		try {
			await busy.run(() => configsApi.updateUDP(result.udp));
		} catch (reason) {
			savingUDP = false;
			if (!(reason instanceof ApiError && reason.saved)) {
				udpFailure = writeFailure(reason);
				return;
			}
			applied = false;
			toasts.warning(errorMessage(reason));
		}
		savingUDP = false;
		udpBaseline = udpSnapshot(udp, defaults.udp);
		if (applied) toasts.success(t('saved'));
		void status.refresh();
	}

	async function saveDNS() {
		if (!ready || busy.value || loading) return;
		const result = readDNS(dns, defaults.dns);
		if (!result.ok) {
			dnsErrors = result.errors;
			await tick();
			dnsForm?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
			return;
		}
		dnsFailure = null;
		let applied = true;
		savingDNS = true;
		try {
			await busy.run(() => configsApi.updateDNS(result.dns));
		} catch (reason) {
			savingDNS = false;
			if (!(reason instanceof ApiError && reason.saved)) {
				dnsFailure = writeFailure(reason);
				return;
			}
			applied = false;
			toasts.warning(errorMessage(reason));
		}
		savingDNS = false;
		dnsBaseline = dnsSnapshot(dns, defaults.dns);
		if (applied) toasts.success(t('saved'));
		void status.refresh();
	}

	async function saveTUN() {
		if (!ready || busy.value || loading) return;
		const result = readTUN(tun, defaults.tun);
		if (!result.ok) {
			tunErrors = result.errors;
			await tick();
			tunForm?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
			return;
		}
		tunFailure = null;
		let applied = true;
		savingTUN = true;
		try {
			await busy.run(() => configsApi.updateTUN(result.tun));
		} catch (reason) {
			savingTUN = false;
			if (!(reason instanceof ApiError && reason.saved)) {
				tunFailure = writeFailure(reason);
				return;
			}
			applied = false;
			toasts.warning(errorMessage(reason));
		}
		savingTUN = false;
		tunBaseline = tunSnapshot(tun, defaults.tun);
		if (applied) toasts.success(t('saved'));
		void status.refresh();
	}

	async function saveTPROXY() {
		if (!ready || busy.value || loading) return;
		const result = readTPROXY(tproxy, defaults.tproxy);
		if (!result.ok) {
			tproxyErrors = result.errors;
			await tick();
			tproxyForm?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
			return;
		}
		tproxyFailure = null;
		let applied = true;
		savingTPROXY = true;
		try {
			await busy.run(() => configsApi.updateTPROXY(result.tproxy));
		} catch (reason) {
			savingTPROXY = false;
			if (!(reason instanceof ApiError && reason.saved)) {
				tproxyFailure = writeFailure(reason);
				return;
			}
			applied = false;
			toasts.warning(errorMessage(reason));
		}
		savingTPROXY = false;
		tproxyBaseline = tproxySnapshot(tproxy, defaults.tproxy);
		if (applied) toasts.success(t('saved'));
		void status.refresh();
	}

	// Ctrl/Cmd+S saves the form owning the focus, else the only dirty one; ambiguity saves nothing.
	function saveFocused() {
		const active = document.activeElement;
		const forms: [HTMLFormElement | null, boolean][] = [
			[addressForm, addressDirty],
			[bypassForm, bypassDirty],
			[ipForm, ipDirty],
			[udpForm, udpDirty],
			[dnsForm, dnsDirty],
			[tunForm, tunDirty],
			[tproxyForm, tproxyDirty]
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
			bind:this={ipForm}
			novalidate
			autocomplete="off"
			aria-labelledby="ip-heading"
			aria-describedby="ip-scope"
			aria-busy={busy.value}
			onsubmit={(event) => {
				event.preventDefault();
				void saveIP();
			}}
		>
			<fieldset class="band" disabled={busy.value}>
				<legend id="ip-heading" class="band-title">{t('ip')}</legend>
				<p id="ip-scope" class="-mt-1 mb-3 text-xs text-fg-muted">{t('ipScope')}</p>
				{#if ipFailure}
					<Banner kind="error" title={ipFailure.title} message={ipFailure.message} />
				{/if}
				<div class="grid items-start gap-4 sm:grid-cols-2">
					<Field
						id="ip-family"
						changed={ipMods.family}
						onreset={() => resetIP('family')}
						label={t('ipFamily')}
						help={t('ipFamilyHelp')}
					>
						{#snippet children({ describedBy })}
							<select
								id="ip-family"
								class="input"
								bind:value={ip.family}
								aria-describedby={describedBy}
							>
								<option value="">{t('ipFamily.both')}</option>
								<option value="ipv4">{t('ipFamily.ipv4')}</option>
								<option value="ipv6">{t('ipFamily.ipv6')}</option>
							</select>
						{/snippet}
					</Field>
				</div>
				<FormActions dirty={ipDirty} disabled={busy.value} saving={savingIP} />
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
			bind:this={dnsForm}
			novalidate
			autocomplete="off"
			aria-labelledby="dns-heading"
			aria-describedby="dns-scope"
			aria-busy={busy.value}
			onsubmit={(event) => {
				event.preventDefault();
				void saveDNS();
			}}
		>
			<fieldset class="band" disabled={busy.value}>
				<legend id="dns-heading" class="band-title">{t('dns')}</legend>
				<p id="dns-scope" class="-mt-1 mb-3 text-xs text-fg-muted">{t('dnsScope')}</p>
				{#if dnsFailure}
					<Banner kind="error" title={dnsFailure.title} message={dnsFailure.message} />
				{/if}
				<div class="grid items-start gap-4 sm:grid-cols-2">
					<Field
						id="dns-mode"
						changed={dnsMods.mode}
						onreset={() => resetDNS('mode')}
						label={t('dnsMode')}
						help={t('dnsModeHelp')}
					>
						{#snippet children({ describedBy })}
							<select
								id="dns-mode"
								class="input"
								bind:value={dns.mode}
								onchange={() => (dnsErrors = {})}
								aria-describedby={describedBy}
							>
								<option value="tcp">{t('dnsMode.tcp')}</option>
								<option value="udp">{t('dnsMode.udp')}</option>
							</select>
						{/snippet}
					</Field>
					<Field
						id="dns-server"
						changed={!dnsUDP && dnsMods.server}
						onreset={() => resetDNS('server')}
						label={t('dnsServer')}
						help={t('dnsServerHelp')}
						error={dnsErrors.dnsServer ? t(dnsErrors.dnsServer) : null}
					>
						{#snippet children({ describedBy, invalid })}
							<input
								id="dns-server"
								class="input font-mono text-[13px]"
								type="text"
								placeholder={t('dnsServerPlaceholder')}
								bind:value={dns.server}
								oninput={() => (dnsErrors.dnsServer = undefined)}
								disabled={dnsUDP}
								aria-invalid={invalid || undefined}
								aria-describedby={describedBy}
								autocapitalize="off"
								spellcheck="false"
							/>
						{/snippet}
					</Field>
					<Field
						id="dns-idle"
						changed={!dnsUDP && dnsMods.idle}
						onreset={() => resetDNS('idle')}
						label={t('dnsIdle')}
						help={t('dnsIdleHelp')}
						error={dnsErrors.dnsIdle ? t(dnsErrors.dnsIdle) : null}
					>
						{#snippet children({ describedBy, invalid })}
							<input
								id="dns-idle"
								class="input font-mono text-[13px]"
								type="text"
								inputmode="numeric"
								bind:value={dns.idle}
								oninput={() => (dnsErrors.dnsIdle = undefined)}
								disabled={dnsUDP}
								aria-invalid={invalid || undefined}
								aria-describedby={describedBy}
							/>
						{/snippet}
					</Field>
				</div>
				<FormActions dirty={dnsDirty} disabled={busy.value} saving={savingDNS} />
			</fieldset>
		</form>

		<form
			bind:this={tunForm}
			novalidate
			autocomplete="off"
			aria-labelledby="tun-heading"
			aria-describedby="tun-scope"
			aria-busy={busy.value}
			onsubmit={(event) => {
				event.preventDefault();
				void saveTUN();
			}}
		>
			<fieldset class="band" disabled={busy.value}>
				<legend id="tun-heading" class="band-title">{t('tun')}</legend>
				<p id="tun-scope" class="-mt-1 mb-3 text-xs text-fg-muted">{t('tunScope')}</p>
				{#if tunFailure}
					<Banner kind="error" title={tunFailure.title} message={tunFailure.message} />
				{/if}
				<div class="grid items-start gap-4 sm:grid-cols-3">
					<Field
						id="tun-name"
						changed={tunMods.name}
						onreset={() => resetTUN('name')}
						label={t('tunName')}
						help={t('tunNameHelp')}
					>
						{#snippet children({ describedBy })}
							<input
								id="tun-name"
								class="input font-mono text-[13px]"
								type="text"
								bind:value={tun.name}
								aria-describedby={describedBy}
								autocapitalize="off"
								spellcheck="false"
							/>
						{/snippet}
					</Field>
					<Field
						id="tun-mtu"
						changed={tunMods.mtu}
						onreset={() => resetTUN('mtu')}
						label={t('tunMTU')}
						help={t('tunMTUHelp')}
						error={tunErrors.tunMTU ? t(tunErrors.tunMTU) : null}
					>
						{#snippet children({ describedBy, invalid })}
							<input
								id="tun-mtu"
								class="input font-mono text-[13px]"
								type="text"
								inputmode="numeric"
								bind:value={tun.mtu}
								oninput={() => (tunErrors.tunMTU = undefined)}
								aria-invalid={invalid || undefined}
								aria-describedby={describedBy}
							/>
						{/snippet}
					</Field>
					<Field
						id="tun-strict-routes"
						changed={tunMods.strictRoutes}
						onreset={() => resetTUN('strictRoutes')}
						label={t('tunStrictRoutes')}
						help={t('tunStrictRoutesHelp')}
					>
						{#snippet children({ describedBy })}
							<select
								id="tun-strict-routes"
								class="input"
								bind:value={tun.strictRoutes}
								aria-describedby={describedBy}
							>
								<option value="">{t('tunStrictRoutes.off')}</option>
								<option value="on">{t('tunStrictRoutes.on')}</option>
							</select>
						{/snippet}
					</Field>
				</div>
				<div class="mt-4 grid items-start gap-4 md:grid-cols-2">
					<Field
						id="tun-addresses"
						changed={tunMods.addresses}
						onreset={() => resetTUN('addresses')}
						label={t('tunAddresses')}
						help={t('tunAddressesHelp')}
					>
						{#snippet children({ describedBy })}
							<textarea
								id="tun-addresses"
								class="textarea font-mono text-[13px]"
								rows="6"
								bind:value={tun.addresses}
								aria-describedby={describedBy}
								spellcheck="false"></textarea>
						{/snippet}
					</Field>
					<Field
						id="tun-routes"
						changed={tunMods.routes}
						onreset={() => resetTUN('routes')}
						label={t('tunRoutes')}
						help={t('tunRoutesHelp')}
					>
						{#snippet children({ describedBy })}
							<textarea
								id="tun-routes"
								class="textarea font-mono text-[13px]"
								rows="6"
								bind:value={tun.routes}
								aria-describedby={describedBy}
								spellcheck="false"></textarea>
						{/snippet}
					</Field>
					<Field
						id="tun-exclude"
						changed={tunMods.exclude}
						onreset={() => resetTUN('exclude')}
						label={t('tunExclude')}
						help={t('tunExcludeHelp')}
					>
						{#snippet children({ describedBy })}
							<textarea
								id="tun-exclude"
								class="textarea font-mono text-[13px]"
								rows="6"
								bind:value={tun.exclude}
								aria-describedby={describedBy}
								spellcheck="false"></textarea>
						{/snippet}
					</Field>
					<Field
						id="tun-include"
						changed={tunMods.include}
						onreset={() => resetTUN('include')}
						label={t('tunInclude')}
						help={t('tunIncludeHelp')}
					>
						{#snippet children({ describedBy })}
							<textarea
								id="tun-include"
								class="textarea font-mono text-[13px]"
								rows="6"
								bind:value={tun.include}
								aria-describedby={describedBy}
								spellcheck="false"></textarea>
						{/snippet}
					</Field>
				</div>
				<FormActions dirty={tunDirty} disabled={busy.value} saving={savingTUN} />
			</fieldset>
		</form>

		<form
			bind:this={tproxyForm}
			novalidate
			autocomplete="off"
			aria-labelledby="tproxy-heading"
			aria-describedby="tproxy-scope"
			aria-busy={busy.value}
			onsubmit={(event) => {
				event.preventDefault();
				void saveTPROXY();
			}}
		>
			<fieldset class="band" disabled={busy.value}>
				<legend id="tproxy-heading" class="band-title">{t('tproxy')}</legend>
				<p id="tproxy-scope" class="-mt-1 mb-3 text-xs text-fg-muted">{t('tproxyScope')}</p>
				{#if tproxyFailure}
					<Banner kind="error" title={tproxyFailure.title} message={tproxyFailure.message} />
				{/if}
				<div class="grid items-start gap-4 sm:grid-cols-2">
					<Field
						id="tproxy-backend"
						changed={tproxyMods.backend}
						onreset={() => resetTPROXY('backend')}
						label={t('tproxyBackend')}
						help={t('tproxyBackendHelp')}
					>
						{#snippet children({ describedBy })}
							<select
								id="tproxy-backend"
								class="input"
								bind:value={tproxy.backend}
								aria-describedby={describedBy}
							>
								<option value="pf">{t('tproxyBackend.pf')}</option>
								<option value="iptables">{t('tproxyBackend.iptables')}</option>
								<option value="nftables">{t('tproxyBackend.nftables')}</option>
								<option value="windivert">{t('tproxyBackend.windivert')}</option>
							</select>
						{/snippet}
					</Field>
				</div>
				<div class="mt-4 grid items-start gap-4 md:grid-cols-2">
					<Field
						id="tproxy-rules"
						changed={tproxyMods.rules}
						onreset={() => resetTPROXY('rules')}
						label={t('tproxyRules')}
						help={t('tproxyRulesHelp')}
					>
						{#snippet children({ describedBy })}
							<textarea
								id="tproxy-rules"
								class="textarea font-mono text-[13px]"
								rows="7"
								bind:value={tproxy.rules}
								aria-describedby={describedBy}
								spellcheck="false"></textarea>
						{/snippet}
					</Field>
					<Field
						id="tproxy-sets"
						changed={tproxyMods.sets}
						onreset={() => resetTPROXY('sets')}
						label={t('tproxySets')}
						help={t('tproxySetsHelp')}
						error={tproxyErrors.tproxySets ? t(tproxyErrors.tproxySets) : null}
					>
						{#snippet children({ describedBy, invalid })}
							<textarea
								id="tproxy-sets"
								class="textarea font-mono text-[13px]"
								rows="7"
								bind:value={tproxy.sets}
								placeholder="office = 10.8.0.0/16, 192.0.2.10"
								oninput={() => (tproxyErrors.tproxySets = undefined)}
								aria-invalid={invalid || undefined}
								aria-describedby={describedBy}
								spellcheck="false"></textarea>
						{/snippet}
					</Field>
				</div>
				<FormActions dirty={tproxyDirty} disabled={busy.value} saving={savingTPROXY} />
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
				<div class="grid gap-4 sm:grid-cols-2">
					{@render fieldSkeleton('h-8')}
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
				<div class="grid gap-4 sm:grid-cols-2">
					{@render fieldSkeleton('h-8')}
					{@render fieldSkeleton('h-8')}
					{@render fieldSkeleton('h-8')}
				</div>
			</div>
			<div class="band">
				<Skeleton class="mb-3 h-5 w-20" />
				<div class="grid gap-4 sm:grid-cols-2">
					{@render fieldSkeleton('h-8')}
					{@render fieldSkeleton('h-8')}
				</div>
				<div class="mt-4 grid gap-4 md:grid-cols-3">
					{@render fieldSkeleton('h-24')}
					{@render fieldSkeleton('h-24')}
					{@render fieldSkeleton('h-24')}
				</div>
			</div>
			<div class="band">
				<Skeleton class="mb-3 h-5 w-20" />
				<div class="grid gap-4 sm:grid-cols-2">
					{@render fieldSkeleton('h-8')}
					{@render fieldSkeleton('h-8')}
				</div>
				<div class="mt-4 grid gap-4 md:grid-cols-2">
					{@render fieldSkeleton('h-24')}
					{@render fieldSkeleton('h-24')}
				</div>
			</div>
		</div>
	{/if}
</div>
