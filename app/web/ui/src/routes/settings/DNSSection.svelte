<script lang="ts">
	import { untrack } from 'svelte';
	import { configsApi } from '../../lib/api';
	import { busy } from '../../lib/busy.svelte';
	import Banner from '../../lib/components/ui/Banner.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import {
		dnsChanged,
		dnsDraftFrom,
		dnsSnapshot,
		keepsLegacyUDP,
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
	import type { WriteFailure } from '../../lib/settings';
	import type { DNS } from '../../lib/types';
	import { focusInvalid, writeSection } from './save';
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

	let dns = $state<DNSDraft>(untrack(() => dnsDraftFrom(stored, defaults)));
	let baseline = $state(untrack(() => dnsSnapshot(dns, defaults)));
	let errors = $state<DNSErrors>({});
	let saving = $state(false);
	let failure = $state<WriteFailure | null>(null);
	let form = $state<HTMLFormElement | null>(null);
	const mods = $derived(dnsChanged(dns, defaults));
	// The dns.mode udp of an earlier configuration leaves the queries alone until a setting here changes.
	const legacy = $derived(keepsLegacyUDP(dns, defaults));
	// A rule the config names that is no longer a proxy rule stays selectable, so it is not silently replaced.
	const rules = $derived.by(() => {
		const current = ruleOfVia(dns.via);
		return current !== null && !proxyRules.includes(current)
			? [current, ...proxyRules]
			: proxyRules;
	});

	$effect.pre(() => {
		dirty = dnsSnapshot(dns, defaults) !== baseline;
	});

	// Reset puts a field's default back and clears the errors of the form.
	function reset(key: 'servers' | 'via' | 'idle') {
		dns = { ...dns, [key]: dnsDraftFrom(null, defaults)[key] };
		errors = {};
	}

	async function save() {
		if (busy.value) return;
		const result = readDNS(dns, defaults);
		if (!result.ok) {
			errors = result.errors;
			await focusInvalid('dns', form);
			return;
		}
		await writeSection(
			() => configsApi.updateDNS(result.dns),
			(value) => (saving = value),
			(value) => (failure = value),
			() => {
				dns.legacyUDP = result.dns.mode === 'udp';
				baseline = dnsSnapshot(dns, defaults);
			}
		);
	}
</script>

<SettingsForm
	section="dns"
	{shown}
	title={t('dns')}
	help={t('dnsScope')}
	{family}
	{failure}
	{dirty}
	{saving}
	onsave={() => void save()}
	bind:form
>
	{#if legacy}
		<Banner kind="info" title={t('dnsLegacyUDP')} message={t('dnsLegacyUDPHelp')} />
	{/if}
	<Field
		id="dns-servers"
		changed={mods.servers}
		onreset={() => reset('servers')}
		label={t('dnsServers')}
		help={t('dnsServersHelp')}
		error={errors.dnsServers ? t(errors.dnsServers) : null}
	>
		{#snippet children({ describedBy, invalid })}
			<textarea
				id="dns-servers"
				class="textarea font-mono text-[13px]"
				rows="4"
				placeholder={t('dnsServersPlaceholder')}
				bind:value={dns.servers}
				oninput={() => (errors.dnsServers = undefined)}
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
				<select id="dns-via" class="input" bind:value={dns.via} aria-describedby={describedBy}>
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
			error={errors.dnsIdle ? t(errors.dnsIdle) : null}
		>
			{#snippet children({ describedBy, invalid })}
				<input
					id="dns-idle"
					class="input font-mono text-[13px]"
					type="text"
					inputmode="numeric"
					bind:value={dns.idle}
					oninput={() => (errors.dnsIdle = undefined)}
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
				/>
			{/snippet}
		</Field>
	</div>
</SettingsForm>
