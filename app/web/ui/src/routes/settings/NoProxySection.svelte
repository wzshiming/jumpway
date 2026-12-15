<script lang="ts">
	import { untrack } from 'svelte';
	import { configsApi } from '../../lib/api';
	import { busy } from '../../lib/busy.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t, type MessageKey } from '../../lib/i18n.svelte';
	import { DEFAULT_NO_PROXY, readLines, type WriteFailure } from '../../lib/settings';
	import { list, type NoProxy } from '../../lib/types';
	import { writeSection } from './save';
	import SettingsForm from './SettingsForm.svelte';

	// The hosts and networks every rule reaches directly, as lists, one entry per line.
	interface Props {
		stored: NoProxy;
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, shown, dirty = $bindable(false) }: Props = $props();

	type Key = keyof typeof DEFAULT_NO_PROXY;
	type BypassDraft = Record<Key, string>;

	const read = (draft: BypassDraft): NoProxy => ({
		list: readLines(draft.list),
		from_env: readLines(draft.from_env),
		from_file: readLines(draft.from_file)
	});
	const snapshot = (draft: BypassDraft) => JSON.stringify(read(draft));

	let bypass = $state<BypassDraft>(
		untrack(() => ({
			list: list(stored.list).join('\n'),
			from_env: list(stored.from_env).join('\n'),
			from_file: list(stored.from_file).join('\n')
		}))
	);
	let baseline = $state(untrack(() => snapshot(bypass)));
	let saving = $state(false);
	let failure = $state<WriteFailure | null>(null);

	$effect.pre(() => {
		dirty = snapshot(bypass) !== baseline;
	});

	async function save() {
		if (busy.value) return;
		const body = read(bypass);
		await writeSection(
			() => configsApi.updateNoProxy(body),
			(value) => (saving = value),
			(value) => (failure = value),
			() => (baseline = snapshot(bypass))
		);
	}

	const FIELDS: { key: Key; id: string; label: MessageKey; hint: MessageKey }[] = [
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
	{failure}
	{dirty}
	{saving}
	onsave={() => void save()}
>
	<div class="grid gap-4 md:grid-cols-3">
		{#each FIELDS as field (field.key)}
			<Field
				id={field.id}
				label={t(field.label)}
				hint={t(field.hint)}
				changed={readLines(bypass[field.key]).join('\n') !== DEFAULT_NO_PROXY[field.key].join('\n')}
				onreset={() => (bypass[field.key] = DEFAULT_NO_PROXY[field.key].join('\n'))}
			>
				{#snippet children({ describedBy })}
					<textarea
						id={field.id}
						class="textarea font-mono text-[13px]"
						rows="8"
						bind:value={bypass[field.key]}
						aria-describedby={describedBy}
						spellcheck="false"></textarea>
				{/snippet}
			</Field>
		{/each}
	</div>
</SettingsForm>
