<script lang="ts">
	import { configsApi } from '../../lib/api';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import {
		downloadsDraftFrom,
		downloadsSnapshot,
		readDownloads,
		type DownloadsDraft
	} from '../../lib/settings';
	import type { DownloadRuleSelection } from '../../lib/types';
	import DownloadSelect from './DownloadSelect.svelte';
	import { createSectionForm } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// The rule the downloads that choose none of their own go through: the IP location databases, the URLs of the
	// lists and the hosts files of the DNS downloaded from a URL.
	interface Props {
		stored: DownloadRuleSelection;
		// The proxy rules the downloads can go through.
		proxyRules: string[];
		shown: boolean;
		dirty?: boolean;
		// Told of the rule each save saved, which the downloads that follow it show.
		onsaved?: (rule: string) => void;
	}

	let { stored, proxyRules, shown, dirty = $bindable(false), onsaved }: Props = $props();

	const form = createSectionForm({
		section: 'downloads',
		draftFrom: () => downloadsDraftFrom(stored),
		snapshot: (draft: DownloadsDraft) => downloadsSnapshot(draft),
		read: (draft) => ({ ok: true, body: readDownloads(draft) }),
		put: (body) => configsApi.updateDownloadRule(body),
		saved: (body) => onsaved?.(body.rule),
		ondirty: (value) => (dirty = value)
	});
</script>

<SettingsForm
	section="downloads"
	{shown}
	title={t('settingsSection.downloads')}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
	bind:form={form.element}
	data-downloads
>
	<div class="grid gap-4 md:grid-cols-2">
		<Field
			id="downloads-rule"
			label={t('downloadsRule')}
			hint={t('downloadsRuleHint')}
			changed={form.draft.rule !== ''}
			onreset={() => (form.draft.rule = '')}
		>
			{#snippet children({ describedBy })}
				<DownloadSelect
					id="downloads-rule"
					bind:value={form.draft.rule}
					{proxyRules}
					{describedBy}
				/>
			{/snippet}
		</Field>
	</div>
</SettingsForm>
