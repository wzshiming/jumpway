<script lang="ts">
	import { onMount } from 'svelte';
	import { shortcut } from '../lib/actions/shortcut';
	import { configsApi, errorMessage } from '../lib/api';
	import { busy } from '../lib/busy.svelte';
	import Banner from '../lib/components/ui/Banner.svelte';
	import Button from '../lib/components/ui/Button.svelte';
	import ErrorBanner from '../lib/components/ui/ErrorBanner.svelte';
	import FormActions from '../lib/components/ui/FormActions.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import Skeleton from '../lib/components/ui/Skeleton.svelte';
	import { confirm } from '../lib/confirm';
	import { t } from '../lib/i18n.svelte';
	import { createLoader } from '../lib/loader.svelte';
	import { moved } from '../lib/moved.svelte';
	import { writeFailure, type WriteFailure } from '../lib/settings';
	import { toasts } from '../lib/toast.svelte';
	import { guardUnsaved } from '../lib/unsavedGuard.svelte';
	import { runWrite } from '../lib/write';

	// config.yaml as text: nothing is parsed here, so comments and spacing round-trip untouched.

	let text = $state('');
	let baseline = $state('');
	let ready = $state(false);
	let saving = $state(false);
	let failure = $state<WriteFailure | null>(null);
	let form = $state<HTMLFormElement | null>(null);

	const dirty = $derived(ready && text !== baseline);

	function adopt(yaml: string) {
		text = yaml;
		baseline = yaml;
		ready = true;
	}

	const loader = createLoader(
		(signal) => configsApi.getRaw(signal),
		(raw) => adopt(raw.yaml)
	);

	onMount(() => {
		loader.load();
		return () => loader.abort();
	});

	guardUnsaved(() => dirty);

	async function save() {
		if (!ready || busy.value || loader.loading) return;
		failure = null;
		const yaml = text;
		moved.beginWrite();
		saving = true;
		const result = await runWrite(() => busy.run(() => configsApi.updateRaw({ yaml })));
		saving = false;
		if (result.kind === 'failed') {
			failure = writeFailure(result.reason);
			return;
		}
		if (result.kind === 'saved') toasts.warning(errorMessage(result.reason));
		const applied = result.kind === 'applied';
		// On disk from here on; whatever the re-read does, the text is not unsaved.
		baseline = yaml;
		if (applied) toasts.success(t('saved'));
		if (await moved.afterWrite('', applied)) return;
		try {
			const raw = await busy.run(() => configsApi.getRaw());
			if (text === yaml) adopt(raw.yaml);
		} catch (reason) {
			failure = { title: t('requestFailed'), message: errorMessage(reason) };
		}
	}

	async function reload() {
		if (!ready || busy.value || loader.loading) return;
		if (dirty) {
			const ok = await confirm({
				message: t('confirmReload'),
				confirmLabel: t('reload'),
				danger: true
			});
			if (!ok || busy.value) return;
		}
		failure = null;
		try {
			const raw = await busy.run(() => configsApi.getRaw());
			adopt(raw.yaml);
			toasts.success(t('reloaded'));
		} catch (reason) {
			failure = { title: t('requestFailed'), message: errorMessage(reason) };
		}
	}
</script>

<PageHeader title={t('page.yaml')} description={t('desc.page.yaml')} />

{#if loader.error}
	<ErrorBanner error={loader.error} onretry={loader.load} />
{:else if ready}
	<form
		bind:this={form}
		novalidate
		autocomplete="off"
		aria-label={t('yaml')}
		aria-busy={busy.value}
		onsubmit={(event) => {
			event.preventDefault();
			void save();
		}}
		use:shortcut={{ key: 's', handler: () => form?.requestSubmit() }}
	>
		{#if failure}
			<Banner kind="error" title={failure.title} message={failure.message} />
		{/if}
		<fieldset class="min-w-0" disabled={busy.value}>
			<label for="yaml-source" class="field-label">{t('yamlSource')}</label>
			<textarea
				id="yaml-source"
				class="textarea min-h-[60vh] resize-y font-mono text-[13px] leading-5 whitespace-pre"
				bind:value={text}
				spellcheck="false"
				autocapitalize="off"
				wrap="off"></textarea>
		</fieldset>
		<FormActions {dirty} disabled={busy.value} {saving} sticky>
			{#snippet secondary()}
				<Button variant="secondary" disabled={busy.value} onclick={() => void reload()}>
					{t('reload')}
				</Button>
			{/snippet}
		</FormActions>
	</form>
{:else}
	<div aria-busy="true">
		<span class="sr-only">{t('loading')}</span>
		<Skeleton class="mb-1.5 h-3 w-32" />
		<Skeleton class="min-h-[60vh] w-full rounded-md" />
		<Skeleton class="mt-4 h-8 w-28 rounded-md" />
	</div>
{/if}
