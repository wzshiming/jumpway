<script lang="ts">
	import { configsApi } from '../../lib/api';
	import Field from '../../lib/components/ui/Field.svelte';
	import { readLines } from '../../lib/fields';
	import { t, type MessageKey } from '../../lib/i18n.svelte';
	import {
		DEFAULT_NO_PROXY,
		noProxyDraftFrom,
		noProxySnapshot,
		readNoProxy,
		type NoProxyDraft
	} from '../../lib/settings';
	import type { NoProxy } from '../../lib/types';
	import { createSectionForm } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// The hosts and networks every rule reaches directly, as lists, one entry per line.
	interface Props {
		stored: NoProxy;
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, shown, dirty = $bindable(false) }: Props = $props();

	const form = createSectionForm({
		section: 'no-proxy',
		draftFrom: () => noProxyDraftFrom(stored),
		snapshot: noProxySnapshot,
		read: (draft) => ({ ok: true, body: readNoProxy(draft) }),
		put: (body) => configsApi.updateNoProxy(body),
		ondirty: (value) => (dirty = value)
	});

	const FIELDS: { key: keyof NoProxyDraft; id: string; label: MessageKey; hint: MessageKey }[] = [
		{ key: 'list', id: 'no-proxy-list', label: 'hostsCIDRs', hint: 'listHint' },
		{ key: 'from_env', id: 'no-proxy-env', label: 'fromEnv', hint: 'envHint' },
		{ key: 'from_file', id: 'no-proxy-files', label: 'fromFiles', hint: 'filesHint' }
	];
</script>

<SettingsForm
	section="no-proxy"
	{shown}
	title={t('noProxy')}
	help={t('noProxyIntro')}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
>
	<div class="grid gap-4 md:grid-cols-3">
		{#each FIELDS as field (field.key)}
			<Field
				id={field.id}
				label={t(field.label)}
				hint={t(field.hint)}
				changed={readLines(form.draft[field.key]).join('\n') !==
					DEFAULT_NO_PROXY[field.key].join('\n')}
				onreset={() => (form.draft[field.key] = DEFAULT_NO_PROXY[field.key].join('\n'))}
			>
				{#snippet children({ describedBy })}
					<textarea
						id={field.id}
						class="textarea font-mono text-[13px]"
						rows="8"
						bind:value={form.draft[field.key]}
						aria-describedby={describedBy}
						spellcheck="false"></textarea>
				{/snippet}
			</Field>
		{/each}
	</div>
</SettingsForm>
