<script lang="ts">
	import { configsApi } from '../../lib/api';
	import Field from '../../lib/components/ui/Field.svelte';
	import {
		dnsChanged,
		dnsDraftFrom,
		dnsSnapshot,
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
	// In pass mode JumpWay leaves the queries alone, and no other setting applies.
	const pass = $derived(form.draft.mode === 'pass');
	// A rule the config names that is no longer a proxy rule stays selectable, so it is not silently replaced.
	const rules = $derived.by(() => {
		const current = ruleOfVia(form.draft.via);
		return current !== null && !proxyRules.includes(current)
			? [current, ...proxyRules]
			: proxyRules;
	});

	// Reset puts a field's default back and clears the errors of the form.
	const reset = (key: keyof DNSDraft) => form.reset(key, dnsDraftFrom(null, defaults)[key]);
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
					bind:value={form.draft.mode}
					aria-describedby={describedBy}
				>
					<option value="">{t('dnsMode.tcp')}</option>
					<option value="udp">{t('dnsMode.udp')}</option>
					<option value="pass">{t('dnsMode.pass')}</option>
				</select>
			{/snippet}
		</Field>
	</div>
	<!-- The settings of how JumpWay asks, which pass mode, leaving the queries alone, takes none of. -->
	<fieldset class="mt-4" disabled={pass} data-dns-answer>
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
		</div>
	</fieldset>
</SettingsForm>
