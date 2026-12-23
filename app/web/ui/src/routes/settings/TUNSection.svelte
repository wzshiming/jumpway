<script lang="ts">
	import { untrack } from 'svelte';
	import { configsApi } from '../../lib/api';
	import { busy } from '../../lib/busy.svelte';
	import {
		followDNS,
		readTUN,
		tunChanged,
		tunDraftFrom,
		tunSnapshot,
		type TUNDraft,
		type TUNErrors
	} from '../../lib/captureSettings';
	import Explain from '../../lib/components/ui/Explain.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import ProcessRules from '../../lib/components/ui/ProcessRules.svelte';
	import { t } from '../../lib/i18n.svelte';
	import type { IPDraft } from '../../lib/ipSettings';
	import type { TUN } from '../../lib/types';
	import { createSectionForm, type SectionRead } from './sectionForm.svelte';
	import CaptureDNSField from './CaptureDNSField.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// The virtual interface that captures traffic routed into it; the draft can be explained
	// without saving it.
	interface Props {
		stored: TUN;
		defaults: TUN;
		// The names of the DNS, which the entry can answer its queries by, and that of the default one, null for none.
		dnsNames: readonly string[];
		dnsDefault: string | null;
		// The DNS the last save of the DNS renamed, from their old names to their new ones, which the entry follows.
		dnsRenamed: Record<string, string>;
		family: IPDraft['family'];
		shown: boolean;
		dirty?: boolean;
		// Once its settings are saved, for the share of the traffic to read its rules again.
		onsaved?: () => void;
	}

	let {
		stored,
		defaults,
		dnsNames,
		dnsDefault,
		dnsRenamed,
		family,
		shown,
		dirty = $bindable(false),
		onsaved
	}: Props = $props();

	const form = createSectionForm({
		section: 'tun',
		saved: () => onsaved?.(),
		draftFrom: () => tunDraftFrom(stored, defaults),
		snapshot: (draft: TUNDraft) => tunSnapshot(draft, defaults),
		read: (draft): SectionRead<TUN, TUNErrors> => {
			const result = readTUN(draft, defaults);
			return result.ok ? { ok: true, body: result.tun } : result;
		},
		put: (body) => configsApi.updateTUN(body),
		ondirty: (value) => (dirty = value)
	});
	const mods = $derived(tunChanged(form.draft, defaults));

	// The server has the entry follow a DNS a save of the DNS renamed, and so does the form, saved draft and all.
	$effect(() => {
		const renamed = dnsRenamed;
		untrack(() => form.follow((draft) => followDNS(draft, renamed)));
	});

	// Reset puts a field's default back and clears the errors of the form.
	const reset = (key: keyof TUNDraft) => form.reset(key, tunDraftFrom(null, defaults)[key]);

	function explain(signal: AbortSignal) {
		const body = form.read();
		return body && configsApi.explainTUN(body, signal);
	}
</script>

<SettingsForm
	section="tun"
	{shown}
	titled
	title={t('tun')}
	{family}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
	bind:form={form.element}
>
	<div class="grid items-start gap-4 sm:grid-cols-3">
		<Field
			id="tun-name"
			changed={mods.name}
			onreset={() => reset('name')}
			label={t('tunName')}
			help={t('tunNameHelp')}
		>
			{#snippet children({ describedBy })}
				<input
					id="tun-name"
					class="input font-mono text-[13px]"
					type="text"
					bind:value={form.draft.name}
					aria-describedby={describedBy}
					autocapitalize="off"
					spellcheck="false"
				/>
			{/snippet}
		</Field>
		<Field
			id="tun-mtu"
			changed={mods.mtu}
			onreset={() => reset('mtu')}
			label={t('tunMTU')}
			help={t('tunMTUHelp')}
			error={form.errors.tunMTU ? t(form.errors.tunMTU) : null}
		>
			{#snippet children({ describedBy, invalid })}
				<input
					id="tun-mtu"
					class="input font-mono text-[13px]"
					type="text"
					inputmode="numeric"
					bind:value={form.draft.mtu}
					oninput={() => (form.errors.tunMTU = undefined)}
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
				/>
			{/snippet}
		</Field>
		<Field
			id="tun-strict-routes"
			changed={mods.strictRoutes}
			onreset={() => reset('strictRoutes')}
			label={t('tunStrictRoutes')}
			help={t('tunStrictRoutesHelp')}
		>
			{#snippet children({ describedBy })}
				<select
					id="tun-strict-routes"
					class="input"
					bind:value={form.draft.strictRoutes}
					aria-describedby={describedBy}
				>
					<option value="">{t('tunStrictRoutes.off')}</option>
					<option value="on">{t('tunStrictRoutes.on')}</option>
				</select>
			{/snippet}
		</Field>
		<Field
			id="tun-stack"
			changed={mods.stack}
			onreset={() => reset('stack')}
			label={t('tunStack')}
			help={t('tunStackHelp')}
		>
			{#snippet children({ describedBy })}
				<select
					id="tun-stack"
					class="input"
					bind:value={form.draft.stack}
					aria-describedby={describedBy}
				>
					<option value="system">{t('tunStack.system')}</option>
					<option value="mixed">{t('tunStack.mixed')}</option>
					<option value="gvisor">{t('tunStack.gvisor')}</option>
				</select>
			{/snippet}
		</Field>
		<CaptureDNSField
			id="tun-dns"
			bind:value={form.draft.dns}
			names={dnsNames}
			defaultName={dnsDefault}
			changed={mods.dns}
			onreset={() => reset('dns')}
		/>
	</div>
	<div class="mt-4 grid items-start gap-4 md:grid-cols-2">
		<Field
			id="tun-addresses"
			changed={mods.addresses}
			onreset={() => reset('addresses')}
			label={t('tunAddresses')}
			help={t('tunAddressesHelp')}
		>
			{#snippet children({ describedBy })}
				<textarea
					id="tun-addresses"
					class="textarea font-mono text-[13px]"
					rows="6"
					bind:value={form.draft.addresses}
					aria-describedby={describedBy}
					spellcheck="false"></textarea>
			{/snippet}
		</Field>
		<Field
			id="tun-rules"
			changed={mods.rules}
			onreset={() => reset('rules')}
			label={t('tunRules')}
			help={t('tunRulesHelp')}
		>
			{#snippet children({ describedBy })}
				<textarea
					id="tun-rules"
					class="textarea font-mono text-[13px]"
					rows="6"
					bind:value={form.draft.rules}
					aria-describedby={describedBy}
					spellcheck="false"></textarea>
			{/snippet}
		</Field>
		<Field
			id="tun-sets"
			changed={mods.sets}
			onreset={() => reset('sets')}
			label={t('tunSets')}
			help={t('tunSetsHelp')}
			error={form.errors.tunSets ? t(form.errors.tunSets) : null}
		>
			{#snippet children({ describedBy, invalid })}
				<textarea
					id="tun-sets"
					class="textarea font-mono text-[13px]"
					rows="6"
					bind:value={form.draft.sets}
					placeholder="office = 10.8.0.0/16, 192.0.2.10"
					oninput={() => (form.errors.tunSets = undefined)}
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
					spellcheck="false"></textarea>
			{/snippet}
		</Field>
	</div>
	{#snippet after()}
		<Explain
			id="tun-explain"
			title={t('tunExplain')}
			help={t('tunExplainHelp')}
			snapshot={tunSnapshot(form.draft, defaults)}
			run={explain}
			disabled={busy.value}
		>
			{#snippet children(explanation)}
				{#if family}
					<p class="text-xs text-fg-muted" data-explain-family-refused={family}>
						{t('explainFamilyRefused', {
							refused: family === 'ipv4' ? 'IPv6' : 'IPv4',
							kept: family === 'ipv4' ? 'IPv4' : 'IPv6'
						})}
					</p>
				{/if}
				<div>
					<h4 class="text-xs font-medium text-fg-muted">
						{t('explainRoutes', { count: explanation.routes.length })}
					</h4>
					<pre class="explain-text mt-1 max-h-64" data-explain-routes>{explanation.routes.join(
							'\n'
						) || t('explainNone')}</pre>
				</div>
				<ProcessRules process={explanation.process} none={t('tunExplainProcessNone')} />
			{/snippet}
		</Explain>
	{/snippet}
</SettingsForm>
