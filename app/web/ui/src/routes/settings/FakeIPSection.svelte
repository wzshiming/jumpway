<script lang="ts">
	import { configsApi } from '../../lib/api';
	import Field from '../../lib/components/ui/Field.svelte';
	import {
		fakeIPChanged,
		fakeIPDraftFrom,
		fakeIPSnapshot,
		readFakeIP,
		type FakeIPDraft,
		type FakeIPErrors
	} from '../../lib/fakeIPSettings';
	import { t } from '../../lib/i18n.svelte';
	import type { IPDraft } from '../../lib/ipSettings';
	import type { FakeIP } from '../../lib/types';
	import { createSectionForm, type SectionRead } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// The fake addresses the TUN and TPROXY entries answer the A and AAAA queries they capture with, whichever DNS they
	// answer by; the default lists show and are not saved.
	interface Props {
		stored: FakeIP;
		defaults: FakeIP;
		family: IPDraft['family'];
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, defaults, family, shown, dirty = $bindable(false) }: Props = $props();

	const form = createSectionForm({
		section: 'fake-ip',
		draftFrom: () => fakeIPDraftFrom(stored, defaults),
		snapshot: (draft: FakeIPDraft) => fakeIPSnapshot(draft, defaults),
		read: (draft): SectionRead<FakeIP, FakeIPErrors> => {
			const result = readFakeIP(draft, defaults);
			return result.ok ? { ok: true, body: result.fakeIP } : result;
		},
		put: (body) => configsApi.updateFakeIP(body),
		ondirty: (value) => (dirty = value)
	});
	const mods = $derived(fakeIPChanged(form.draft, defaults));

	// Reset puts a field's default back and clears the errors of the form.
	const reset = (key: keyof FakeIPDraft) => form.reset(key, fakeIPDraftFrom(null, defaults)[key]);
</script>

<SettingsForm
	section="fake-ip"
	{shown}
	title={t('fakeIPTitle')}
	{family}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
	bind:form={form.element}
>
	<div class="grid items-start gap-4 sm:grid-cols-2">
		<Field
			id="fake-ip-enabled"
			changed={mods.enabled}
			onreset={() => reset('enabled')}
			label={t('fakeIP')}
			help={t('fakeIPHelp')}
		>
			{#snippet children({ describedBy })}
				<select
					id="fake-ip-enabled"
					class="input"
					bind:value={form.draft.enabled}
					aria-describedby={describedBy}
				>
					<option value="">{t('fakeIP.off')}</option>
					<option value="on">{t('fakeIP.on')}</option>
				</select>
			{/snippet}
		</Field>
	</div>
	<!-- The ranges and the filter are kept while fake IP is off, for it to be turned on again as it was. -->
	{#if form.draft.enabled === 'on' || mods.ranges || mods.filter}
		<div class="mt-4 grid items-start gap-4 sm:grid-cols-2">
			<Field
				id="fake-ip-ranges"
				changed={mods.ranges}
				onreset={() => reset('ranges')}
				label={t('fakeRanges')}
				help={t('fakeRangesHelp')}
				error={form.errors.fakeRanges ? t(form.errors.fakeRanges) : null}
			>
				{#snippet children({ describedBy, invalid })}
					<textarea
						id="fake-ip-ranges"
						class="textarea font-mono text-[13px]"
						rows="2"
						bind:value={form.draft.ranges}
						oninput={() => (form.errors.fakeRanges = undefined)}
						aria-invalid={invalid || undefined}
						aria-describedby={describedBy}
						autocapitalize="off"
						spellcheck="false"></textarea>
				{/snippet}
			</Field>
			<Field
				id="fake-ip-filter"
				changed={mods.filter}
				onreset={() => reset('filter')}
				label={t('fakeFilter')}
				help={t('fakeFilterHelp')}
				error={form.errors.fakeFilter ? t(form.errors.fakeFilter) : null}
			>
				{#snippet children({ describedBy, invalid })}
					<textarea
						id="fake-ip-filter"
						class="textarea font-mono text-[13px]"
						rows="4"
						bind:value={form.draft.filter}
						oninput={() => (form.errors.fakeFilter = undefined)}
						aria-invalid={invalid || undefined}
						aria-describedby={describedBy}
						autocapitalize="off"
						spellcheck="false"></textarea>
				{/snippet}
			</Field>
		</div>
	{/if}
</SettingsForm>
