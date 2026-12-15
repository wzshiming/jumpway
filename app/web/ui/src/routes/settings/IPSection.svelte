<script lang="ts">
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { configsApi } from '../../lib/api';
	import { ipChanged, ipDraftFrom, ipSnapshot, readIP, type IPDraft } from '../../lib/ipSettings';
	import type { IP } from '../../lib/types';
	import { createSectionForm } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// The IP families JumpWay uses; UDP, DNS, TUN and TPROXY follow the saved choice.
	interface Props {
		stored: IP;
		defaults: IP;
		shown: boolean;
		dirty?: boolean;
		// The family the saved settings keep, '' for both; updated on every save.
		family?: IPDraft['family'];
	}

	let {
		stored,
		defaults,
		shown,
		dirty = $bindable(false),
		family = $bindable('')
	}: Props = $props();

	const form = createSectionForm({
		section: 'ip',
		draftFrom: () => ipDraftFrom(stored, defaults),
		snapshot: (draft: IPDraft) => ipSnapshot(draft),
		read: (draft) => ({ ok: true, body: readIP(draft, defaults) }),
		put: (body) => configsApi.updateIP(body),
		ondirty: (value) => (dirty = value)
	});
	const mods = $derived(ipChanged(form.draft, defaults));

	$effect.pre(() => {
		family = (JSON.parse(form.baseline) as IPDraft).family;
	});
</script>

<SettingsForm
	section="ip"
	{shown}
	title={t('ip')}
	help={t('ipIntro')}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
>
	<div class="grid items-start gap-4 sm:grid-cols-2">
		<Field
			id="ip-family"
			changed={mods.family}
			onreset={() => form.reset('family', ipDraftFrom(null, defaults).family)}
			label={t('ipFamily')}
			help={t('ipFamilyHelp')}
		>
			{#snippet children({ describedBy })}
				<select
					id="ip-family"
					class="input"
					bind:value={form.draft.family}
					aria-describedby={describedBy}
				>
					<option value="">{t('ipFamily.both')}</option>
					<option value="ipv4">{t('ipFamily.ipv4')}</option>
					<option value="ipv6">{t('ipFamily.ipv6')}</option>
				</select>
			{/snippet}
		</Field>
	</div>
</SettingsForm>
