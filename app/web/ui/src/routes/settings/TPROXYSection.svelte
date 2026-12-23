<script lang="ts">
	import { untrack } from 'svelte';
	import { configsApi } from '../../lib/api';
	import { busy } from '../../lib/busy.svelte';
	import {
		followDNS,
		readTPROXY,
		tproxyChanged,
		tproxyDraftFrom,
		tproxySnapshot,
		type TPROXYDraft,
		type TPROXYErrors
	} from '../../lib/captureSettings';
	import Explain from '../../lib/components/ui/Explain.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import TPROXYExplanation from '../../lib/components/ui/TPROXYExplanation.svelte';
	import { t } from '../../lib/i18n.svelte';
	import type { IPDraft } from '../../lib/ipSettings';
	import type { TPROXY } from '../../lib/types';
	import { createSectionForm, type SectionRead } from './sectionForm.svelte';
	import CaptureDNSField from './CaptureDNSField.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// The packet filter rules that redirect traffic to JumpWay; the draft can be explained
	// without saving it.
	interface Props {
		stored: TPROXY;
		defaults: TPROXY;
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
		section: 'tproxy',
		saved: () => onsaved?.(),
		draftFrom: () => tproxyDraftFrom(stored, defaults),
		snapshot: (draft: TPROXYDraft) => tproxySnapshot(draft, defaults),
		read: (draft): SectionRead<TPROXY, TPROXYErrors> => {
			const result = readTPROXY(draft, defaults);
			return result.ok ? { ok: true, body: result.tproxy } : result;
		},
		put: (body) => configsApi.updateTPROXY(body),
		ondirty: (value) => (dirty = value)
	});
	const mods = $derived(tproxyChanged(form.draft, defaults));

	// The server has the entry follow a DNS a save of the DNS renamed, and so does the form, saved draft and all.
	$effect(() => {
		const renamed = dnsRenamed;
		untrack(() => form.follow((draft) => followDNS(draft, renamed)));
	});

	// Reset puts a field's default back and clears the errors of the form.
	const reset = (key: keyof TPROXYDraft) => form.reset(key, tproxyDraftFrom(null, defaults)[key]);

	function explain(signal: AbortSignal) {
		const body = form.read();
		return body && configsApi.explainTPROXY(body, signal);
	}
</script>

<SettingsForm
	section="tproxy"
	{shown}
	titled
	title={t('tproxy')}
	{family}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
	bind:form={form.element}
>
	<div class="grid items-start gap-4 sm:grid-cols-2">
		<Field
			id="tproxy-backend"
			changed={mods.backend}
			onreset={() => reset('backend')}
			label={t('tproxyBackend')}
			help={t('tproxyBackendHelp')}
		>
			{#snippet children({ describedBy })}
				<select
					id="tproxy-backend"
					class="input"
					bind:value={form.draft.backend}
					aria-describedby={describedBy}
				>
					<option value="pf">{t('tproxyBackend.pf')}</option>
					<option value="iptables">{t('tproxyBackend.iptables')}</option>
					<option value="nftables">{t('tproxyBackend.nftables')}</option>
					<option value="windivert">{t('tproxyBackend.windivert')}</option>
				</select>
			{/snippet}
		</Field>
		<CaptureDNSField
			id="tproxy-dns"
			bind:value={form.draft.dns}
			names={dnsNames}
			defaultName={dnsDefault}
			changed={mods.dns}
			onreset={() => reset('dns')}
		/>
	</div>
	<div class="mt-4 grid items-start gap-4 md:grid-cols-2">
		<Field
			id="tproxy-rules"
			changed={mods.rules}
			onreset={() => reset('rules')}
			label={t('tproxyRules')}
			help={t('tproxyRulesHelp')}
		>
			{#snippet children({ describedBy })}
				<textarea
					id="tproxy-rules"
					class="textarea font-mono text-[13px]"
					rows="7"
					bind:value={form.draft.rules}
					aria-describedby={describedBy}
					spellcheck="false"></textarea>
			{/snippet}
		</Field>
		<Field
			id="tproxy-sets"
			changed={mods.sets}
			onreset={() => reset('sets')}
			label={t('tproxySets')}
			help={t('tproxySetsHelp')}
			error={form.errors.tproxySets ? t(form.errors.tproxySets) : null}
		>
			{#snippet children({ describedBy, invalid })}
				<textarea
					id="tproxy-sets"
					class="textarea font-mono text-[13px]"
					rows="7"
					bind:value={form.draft.sets}
					placeholder="office = 10.8.0.0/16, 192.0.2.10"
					oninput={() => (form.errors.tproxySets = undefined)}
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
					spellcheck="false"></textarea>
			{/snippet}
		</Field>
	</div>
	{#snippet after()}
		<Explain
			id="tproxy-explain"
			title={t('tproxyExplain')}
			help={t('tproxyExplainHelp')}
			snapshot={tproxySnapshot(form.draft, defaults)}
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
				<TPROXYExplanation {explanation} />
			{/snippet}
		</Explain>
	{/snippet}
</SettingsForm>
