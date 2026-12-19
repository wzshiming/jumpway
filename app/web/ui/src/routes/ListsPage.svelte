<script lang="ts">
	import { onMount } from 'svelte';
	import { shortcut } from '../lib/actions/shortcut';
	import { configsApi } from '../lib/api';
	import ErrorBanner from '../lib/components/ui/ErrorBanner.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import Skeleton from '../lib/components/ui/Skeleton.svelte';
	import { t } from '../lib/i18n.svelte';
	import { list } from '../lib/list';
	import { listUsers, sourceDefaults, type SourceDefaults } from '../lib/listsSettings';
	import { createLoader } from '../lib/loader.svelte';
	import { isForward } from '../lib/rule';
	import { sectionHelp } from '../lib/settingsSections.svelte';
	import type { Lists, Routing } from '../lib/types';
	import { guardUnsaved } from '../lib/unsavedGuard.svelte';
	import ListsForm from './lists/ListsForm.svelte';

	// The lists the routes of the rules match by name, under the rules in the sidebar: a page of its
	// own, as a rule is, with the form of every list.

	interface Stored {
		lists: Lists;
		routing: Routing;
		// The proxy rules a URL can download through.
		proxyRules: string[];
		// The defaults, which a URL follows where it chooses nothing of its own.
		defaults: SourceDefaults;
		// The rules whose routing matches by each list, by list name.
		users: Record<string, string[]>;
	}

	let dirty = $state(false);
	let container = $state<HTMLElement | null>(null);

	async function fetchStored(signal: AbortSignal): Promise<Stored> {
		const [lists, routing, rules, defaults] = await Promise.all([
			configsApi.getLists(signal),
			configsApi.getRouting(signal),
			configsApi.listRules(signal),
			configsApi.getDefaultSettings(signal)
		]);
		return {
			lists: lists ?? {},
			routing,
			proxyRules: list(rules)
				.filter((rule) => !isForward(rule))
				.map((rule) => rule.name),
			defaults: sourceDefaults(defaults, routing.default_update_interval),
			users: listUsers(list(rules))
		};
	}

	const loader = createLoader(fetchStored);
	const stored = $derived(loader.value);

	onMount(() => {
		loader.load();
		return () => loader.abort();
	});

	guardUnsaved(() => dirty);

	function save() {
		container
			?.querySelector<HTMLFormElement>('[data-settings-panel="lists"] form')
			?.requestSubmit();
	}
</script>

<div bind:this={container} use:shortcut={{ key: 's', handler: save }}>
	<PageHeader
		title={t('page.lists')}
		description={sectionHelp('lists', stored?.routing.cache_dir)}
	/>

	{#if loader.error}
		<ErrorBanner error={loader.error} onretry={loader.load} />
	{:else if stored}
		<ListsForm
			stored={stored.lists}
			routing={stored.routing}
			users={stored.users}
			proxyRules={stored.proxyRules}
			defaults={stored.defaults}
			bind:dirty
		/>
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
