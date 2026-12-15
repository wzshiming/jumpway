<script lang="ts">
	import { untrack } from 'svelte';
	import { configsApi } from '../../lib/api';
	import { busy } from '../../lib/busy.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import {
		dnsChanged,
		dnsDraftFrom,
		dnsSnapshot,
		readDNS,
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
		family: IPDraft['family'];
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, defaults, family, shown, dirty = $bindable(false) }: Props = $props();

	let dns = $state<DNSDraft>(untrack(() => dnsDraftFrom(stored, defaults)));
	let baseline = $state(untrack(() => dnsSnapshot(dns, defaults)));
	let errors = $state<DNSErrors>({});
	let saving = $state(false);
	let failure = $state<WriteFailure | null>(null);
	let form = $state<HTMLFormElement | null>(null);
	const mods = $derived(dnsChanged(dns, defaults));
	// Mode udp ignores the server and idle; they keep their drafts but are neither sent nor checked.
	const viaUDP = $derived(dns.mode === 'udp');

	$effect.pre(() => {
		dirty = dnsSnapshot(dns, defaults) !== baseline;
	});

	// Reset puts a field's default back and clears the errors of the form.
	function reset(key: keyof DNSDraft) {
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
			() => (baseline = dnsSnapshot(dns, defaults))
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
	<div class="grid items-start gap-4 sm:grid-cols-2">
		<Field
			id="dns-mode"
			changed={mods.mode}
			onreset={() => reset('mode')}
			label={t('dnsMode')}
			help={t('dnsModeHelp')}
		>
			{#snippet children({ describedBy })}
				<select
					id="dns-mode"
					class="input"
					bind:value={dns.mode}
					onchange={() => (errors = {})}
					aria-describedby={describedBy}
				>
					<option value="tcp">{t('dnsMode.tcp')}</option>
					<option value="udp">{t('dnsMode.udp')}</option>
				</select>
			{/snippet}
		</Field>
		<Field
			id="dns-server"
			changed={!viaUDP && mods.server}
			onreset={() => reset('server')}
			label={t('dnsServer')}
			help={t('dnsServerHelp')}
			error={errors.dnsServer ? t(errors.dnsServer) : null}
		>
			{#snippet children({ describedBy, invalid })}
				<input
					id="dns-server"
					class="input font-mono text-[13px]"
					type="text"
					placeholder={t('dnsServerPlaceholder')}
					bind:value={dns.server}
					oninput={() => (errors.dnsServer = undefined)}
					disabled={viaUDP}
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
					autocapitalize="off"
					spellcheck="false"
				/>
			{/snippet}
		</Field>
		<Field
			id="dns-idle"
			changed={!viaUDP && mods.idle}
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
					disabled={viaUDP}
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
				/>
			{/snippet}
		</Field>
	</div>
</SettingsForm>
