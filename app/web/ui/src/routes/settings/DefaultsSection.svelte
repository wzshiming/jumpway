<script lang="ts">
	import { configsApi } from '../../lib/api';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { DEFAULT_INTERVALS, intervalChoices, intervalLabel } from '../../lib/listsSettings';
	import {
		defaultsDraftFrom,
		defaultsSnapshot,
		readDefaults,
		type DefaultsDraft
	} from '../../lib/settings';
	import type { DefaultSettings } from '../../lib/types';
	import DownloadSelect from './DownloadSelect.svelte';
	import { createSectionForm } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// What the items that leave a field empty follow: the rule the IP location databases, the URLs of the lists and
	// the hosts files of the DNS download through, and how often those URLs and hosts files are downloaded again.
	interface Props {
		stored: DefaultSettings;
		// The proxy rules the downloads can go through.
		proxyRules: string[];
		shown: boolean;
		dirty?: boolean;
		// Told of the defaults each save saved, which the items that follow them show.
		onsaved?: (defaults: DefaultSettings) => void;
	}

	let { stored, proxyRules, shown, dirty = $bindable(false), onsaved }: Props = $props();

	const form = createSectionForm({
		section: 'defaults',
		draftFrom: () => defaultsDraftFrom(stored),
		snapshot: (draft: DefaultsDraft) => defaultsSnapshot(draft),
		read: (draft) => ({ ok: true, body: readDefaults(draft) }),
		put: (body) => configsApi.updateDefaultSettings(body),
		saved: (body) => onsaved?.(body),
		ondirty: (value) => (dirty = value)
	});

	const intervals = $derived(intervalChoices(DEFAULT_INTERVALS, form.draft.updateInterval));
</script>

<SettingsForm
	section="defaults"
	{shown}
	title={t('settingsSection.defaults')}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
	bind:form={form.element}
	data-defaults
>
	<div class="grid gap-4 md:grid-cols-2">
		<Field
			id="defaults-download"
			label={t('downloadThrough')}
			hint={t('defaultsDownloadHint')}
			changed={form.draft.downloadRule !== ''}
			onreset={() => (form.draft.downloadRule = '')}
		>
			{#snippet children({ describedBy })}
				<DownloadSelect
					id="defaults-download"
					bind:value={form.draft.downloadRule}
					{proxyRules}
					{describedBy}
				/>
			{/snippet}
		</Field>
		<Field
			id="defaults-interval"
			label={t('updateInterval')}
			hint={t('defaultsIntervalHint')}
			changed={form.draft.updateInterval !== ''}
			onreset={() => (form.draft.updateInterval = '')}
		>
			{#snippet children({ describedBy })}
				<select
					id="defaults-interval"
					class="input"
					bind:value={form.draft.updateInterval}
					aria-describedby={describedBy}
				>
					{#each intervals as value (value)}
						<option {value}>{intervalLabel(value)}</option>
					{/each}
				</select>
			{/snippet}
		</Field>
	</div>
</SettingsForm>
