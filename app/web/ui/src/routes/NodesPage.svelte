<script lang="ts">
	import { onMount } from 'svelte';
	import { shortcut } from '../lib/actions/shortcut';
	import { configsApi } from '../lib/api';
	import ErrorBanner from '../lib/components/ui/ErrorBanner.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import Skeleton from '../lib/components/ui/Skeleton.svelte';
	import { t } from '../lib/i18n.svelte';
	import { createLoader } from '../lib/loader.svelte';
	import { sectionHelp } from '../lib/settingsSections.svelte';
	import type { Nodes } from '../lib/types';
	import { guardUnsaved } from '../lib/unsavedGuard.svelte';
	import NodesForm from './nodes/NodesForm.svelte';

	// The nodes the hops of the rules name, under the rules in the sidebar: a page of its own, as the
	// lists have, with the form of every node and of the SSH config more are loaded from.

	let dirty = $state(false);
	let container = $state<HTMLElement | null>(null);

	const loader = createLoader((signal: AbortSignal): Promise<Nodes> => configsApi.getNodes(signal));
	const stored = $derived(loader.value);

	onMount(() => {
		loader.load();
		return () => loader.abort();
	});

	guardUnsaved(() => dirty);

	function save() {
		container
			?.querySelector<HTMLFormElement>('[data-settings-panel="nodes"] form')
			?.requestSubmit();
	}
</script>

<div bind:this={container} use:shortcut={{ key: 's', handler: save }}>
	<PageHeader title={t('page.nodes')} description={sectionHelp('nodes')} />

	{#if loader.error}
		<ErrorBanner error={loader.error} onretry={loader.load} />
	{:else if stored}
		<NodesForm {stored} reload={() => configsApi.getNodes()} bind:dirty />
	{:else}
		<div aria-busy="true">
			<span class="sr-only">{t('loading')}</span>
			<div class="band pt-0">
				<Skeleton class="mb-3 h-5 w-20" />
				<Skeleton class="h-32 w-full rounded-lg" />
			</div>
		</div>
	{/if}
</div>
