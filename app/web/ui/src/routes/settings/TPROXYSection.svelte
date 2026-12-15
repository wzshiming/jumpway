<script lang="ts">
	import { untrack } from 'svelte';
	import { configsApi } from '../../lib/api';
	import { busy } from '../../lib/busy.svelte';
	import {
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
	import type { WriteFailure } from '../../lib/settings';
	import type { TPROXY } from '../../lib/types';
	import { focusInvalid, writeSection } from './save';
	import SettingsForm from './SettingsForm.svelte';

	// The packet filter rules that redirect traffic to JumpWay; the draft can be explained
	// without saving it.
	interface Props {
		stored: TPROXY;
		defaults: TPROXY;
		family: IPDraft['family'];
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, defaults, family, shown, dirty = $bindable(false) }: Props = $props();

	let tproxy = $state<TPROXYDraft>(untrack(() => tproxyDraftFrom(stored, defaults)));
	let baseline = $state(untrack(() => tproxySnapshot(tproxy, defaults)));
	let errors = $state<TPROXYErrors>({});
	let saving = $state(false);
	let failure = $state<WriteFailure | null>(null);
	let form = $state<HTMLFormElement | null>(null);
	const mods = $derived(tproxyChanged(tproxy, defaults));

	$effect.pre(() => {
		dirty = tproxySnapshot(tproxy, defaults) !== baseline;
	});

	// Reset puts a field's default back and clears the errors of the form.
	function reset(key: keyof TPROXYDraft) {
		tproxy = { ...tproxy, [key]: tproxyDraftFrom(null, defaults)[key] };
		errors = {};
	}

	// The draft as the server takes it, or null with its errors marked and the first focused.
	function read() {
		const result = readTPROXY(tproxy, defaults);
		if (result.ok) return result.tproxy;
		errors = result.errors;
		void focusInvalid('tproxy', form);
		return null;
	}

	function explain(signal: AbortSignal) {
		const body = read();
		return body && configsApi.explainTPROXY(body, signal);
	}

	async function save() {
		if (busy.value) return;
		const body = read();
		if (!body) return;
		await writeSection(
			() => configsApi.updateTPROXY(body),
			(value) => (saving = value),
			(value) => (failure = value),
			() => (baseline = tproxySnapshot(tproxy, defaults))
		);
	}
</script>

<SettingsForm
	section="tproxy"
	{shown}
	title={t('tproxy')}
	help={t('captureIntro') + ' ' + t('tproxyScope')}
	{family}
	{failure}
	{dirty}
	{saving}
	onsave={() => void save()}
	bind:form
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
					bind:value={tproxy.rules}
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
			error={errors.tproxySets ? t(errors.tproxySets) : null}
		>
			{#snippet children({ describedBy, invalid })}
				<textarea
					id="tproxy-sets"
					class="textarea font-mono text-[13px]"
					rows="7"
					bind:value={tproxy.sets}
					placeholder="office = 10.8.0.0/16, 192.0.2.10"
					oninput={() => (errors.tproxySets = undefined)}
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
			snapshot={tproxySnapshot(tproxy, defaults)}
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
