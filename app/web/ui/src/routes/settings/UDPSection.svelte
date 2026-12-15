<script lang="ts">
	import { configsApi } from '../../lib/api';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import type { IPDraft } from '../../lib/ipSettings';
	import type { UDP } from '../../lib/types';
	import {
		readUDP,
		udpChanged,
		udpDraftFrom,
		udpSnapshot,
		type UDPDraft,
		type UDPErrors
	} from '../../lib/udpSettings';
	import { createSectionForm, type SectionRead } from './sectionForm.svelte';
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

	const form = createSectionForm({
		section: 'udp',
		draftFrom: () => udpDraftFrom(stored, defaults),
		snapshot: (draft: UDPDraft) => udpSnapshot(draft, defaults),
		read: (draft): SectionRead<UDP, UDPErrors> => {
			const result = readUDP(draft, defaults);
			return result.ok ? { ok: true, body: result.udp } : result;
		},
		put: (body) => configsApi.updateUDP(body),
		ondirty: (value) => (dirty = value)
	});
	const mods = $derived(udpChanged(form.draft, defaults));

	// Reset puts a field's default back and clears the errors of the form.
	const reset = (key: keyof UDPDraft) => form.reset(key, udpDraftFrom(null, defaults)[key]);
</script>

<SettingsForm
	section="udp"
	{shown}
	title={t('udp')}
	help={t('udpScope')}
	{family}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
	bind:form={form.element}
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
				<select
					id="udp-mode"
					class="input"
					bind:value={form.draft.mode}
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
			changed={mods.nat}
			onreset={() => reset('nat')}
			label={t('udpNat')}
			help={t('udpNatHelp')}
		>
			{#snippet children({ describedBy })}
				<select
					id="udp-nat"
					class="input"
					bind:value={form.draft.nat}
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
			changed={mods.idle}
			onreset={() => reset('idle')}
			label={t('udpIdle')}
			help={t('udpIdleHelp')}
			error={form.errors.udpIdle ? t(form.errors.udpIdle) : null}
		>
			{#snippet children({ describedBy, invalid })}
				<input
					id="udp-idle"
					class="input font-mono text-[13px]"
					type="text"
					inputmode="numeric"
					bind:value={form.draft.idle}
					oninput={() => (form.errors.udpIdle = undefined)}
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
				/>
			{/snippet}
		</Field>
	</div>
</SettingsForm>
