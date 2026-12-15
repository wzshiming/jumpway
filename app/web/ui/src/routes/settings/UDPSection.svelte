<script lang="ts">
	import { untrack } from 'svelte';
	import { configsApi } from '../../lib/api';
	import { busy } from '../../lib/busy.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import type { IPDraft } from '../../lib/ipSettings';
	import type { WriteFailure } from '../../lib/settings';
	import type { UDP } from '../../lib/types';
	import {
		readUDP,
		udpChanged,
		udpDraftFrom,
		udpSnapshot,
		type UDPDraft,
		type UDPErrors
	} from '../../lib/udpSettings';
	import { focusInvalid, writeSection } from './save';
	import SettingsForm from './SettingsForm.svelte';

	// How the UDP of every rule is carried; unset fields show their default and are not saved.
	interface Props {
		stored: UDP;
		defaults: UDP;
		family: IPDraft['family'];
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, defaults, family, shown, dirty = $bindable(false) }: Props = $props();

	let udp = $state<UDPDraft>(untrack(() => udpDraftFrom(stored, defaults)));
	let baseline = $state(untrack(() => udpSnapshot(udp, defaults)));
	let errors = $state<UDPErrors>({});
	let saving = $state(false);
	let failure = $state<WriteFailure | null>(null);
	let form = $state<HTMLFormElement | null>(null);
	const mods = $derived(udpChanged(udp, defaults));

	$effect.pre(() => {
		dirty = udpSnapshot(udp, defaults) !== baseline;
	});

	// Reset puts a field's default back and clears the errors of the form.
	function reset(key: keyof UDPDraft) {
		udp = { ...udp, [key]: udpDraftFrom(null, defaults)[key] };
		errors = {};
	}

	async function save() {
		if (busy.value) return;
		const result = readUDP(udp, defaults);
		if (!result.ok) {
			errors = result.errors;
			await focusInvalid('udp', form);
			return;
		}
		await writeSection(
			() => configsApi.updateUDP(result.udp),
			(value) => (saving = value),
			(value) => (failure = value),
			() => (baseline = udpSnapshot(udp, defaults))
		);
	}
</script>

<SettingsForm
	section="udp"
	{shown}
	title={t('udp')}
	help={t('udpScope')}
	{family}
	{failure}
	{dirty}
	{saving}
	onsave={() => void save()}
	bind:form
>
	<div class="grid items-start gap-4 sm:grid-cols-3">
		<Field
			id="udp-mode"
			changed={mods.mode}
			onreset={() => reset('mode')}
			label={t('udpMode')}
			help={t('udpModeHelp')}
		>
			{#snippet children({ describedBy })}
				<select id="udp-mode" class="input" bind:value={udp.mode} aria-describedby={describedBy}>
					<option value="">{t('optionDefault')}</option>
					<option value="proxy">{t('udpMode.proxy')}</option>
					<option value="direct">{t('udpMode.direct')}</option>
					<option value="block">{t('udpMode.block')}</option>
				</select>
			{/snippet}
		</Field>
		<Field
			id="udp-nat"
			changed={mods.nat}
			onreset={() => reset('nat')}
			label={t('udpNat')}
			help={t('udpNatHelp')}
		>
			{#snippet children({ describedBy })}
				<select id="udp-nat" class="input" bind:value={udp.nat} aria-describedby={describedBy}>
					<option value="">{t('udpNat.auto')}</option>
					<option value="full-cone">{t('udpNat.fullCone')}</option>
					<option value="symmetric">{t('udpNat.symmetric')}</option>
				</select>
			{/snippet}
		</Field>
		<Field
			id="udp-idle"
			changed={mods.idle}
			onreset={() => reset('idle')}
			label={t('udpIdle')}
			help={t('udpIdleHelp')}
			error={errors.udpIdle ? t(errors.udpIdle) : null}
		>
			{#snippet children({ describedBy, invalid })}
				<input
					id="udp-idle"
					class="input font-mono text-[13px]"
					type="text"
					inputmode="numeric"
					bind:value={udp.idle}
					oninput={() => (errors.udpIdle = undefined)}
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
				/>
			{/snippet}
		</Field>
	</div>
</SettingsForm>
