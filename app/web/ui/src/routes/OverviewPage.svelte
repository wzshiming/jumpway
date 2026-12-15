<script lang="ts">
	import { onMount } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import IconPlus from '~icons/lucide/plus';
	import { errorMessage } from '../lib/api';
	import Banner from '../lib/components/ui/Banner.svelte';
	import Button from '../lib/components/ui/Button.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import { t } from '../lib/i18n.svelte';
	import { NEW_RULE_ROUTE } from '../lib/routes';
	import { ruleActions } from '../lib/ruleActions';
	import { RuleList } from '../lib/ruleList.svelte';
	import { stats } from '../lib/stats.svelte';
	import { status } from '../lib/status.svelte';
	import { list } from '../lib/types';
	import KpiStrip from './overview/KpiStrip.svelte';
	import RuleCard from './overview/RuleCard.svelte';
	import RuleCardSkeleton from './overview/RuleCardSkeleton.svelte';

	const ruleList = new RuleList();
	// Names with a write or a delete question in flight; only their own switch and Delete wait.
	const pending = new SvelteSet<string>();
	// Aborted when the page is left: a re-read still in flight then never becomes a write.
	const scope = new AbortController();

	onMount(() => {
		ruleList.load();
		const unsubscribe = stats.subscribe();
		return () => {
			scope.abort();
			ruleList.abort();
			unsubscribe();
		};
	});

	const { setEnabled, remove } = ruleActions({
		signal: scope.signal,
		pending,
		// What the backend now stores replaces the overview's copy; after unmount nothing is touched.
		adopt(stored) {
			if (scope.signal.aborted || !ruleList.rules) return;
			ruleList.rules = ruleList.rules.map((rule) => (rule.name === stored.name ? stored : rule));
			void status.refresh();
			// A list read still open was asked before this write: its answer may predate it, so ask again.
			if (ruleList.reading) ruleList.load();
		},
		forget(name) {
			if (scope.signal.aborted || !ruleList.rules) return;
			ruleList.rules = ruleList.rules.filter((rule) => rule.name !== name);
			void status.refresh();
			ruleList.load();
		},
		reload: ruleList.load
	});

	const rules = $derived(ruleList.rules);
	const runtimeRules = $derived(list(status.data?.rules));
	const runtimeOf = (name: string) => runtimeRules.find((rule) => rule.name === name) ?? null;
	const statsOf = (name: string) =>
		list(stats.data?.rules).find((rule) => rule.name === name)?.stats ?? null;
</script>

<PageHeader title={t('page.overview')} description={t('desc.page.overview')} />

<KpiStrip {rules} />

<!-- @container: the grid fills 18rem columns into the width beside the sidebar, not the viewport. -->
<section class="@container pt-5" aria-label={t('rules')} aria-busy={ruleList.loading}>
	{#if ruleList.error}
		<Banner kind="error" title={errorMessage(ruleList.error)} message={null}>
			<Button variant="secondary" onclick={ruleList.load}>{t('retry')}</Button>
		</Banner>
	{:else}
		{#if !rules}
			<span class="sr-only">{t('loading')}</span>
		{/if}
		<!-- One grid for the skeletons and the cards: what lands does not move. -->
		<div class="grid grid-cols-[repeat(auto-fill,minmax(18rem,1fr))] gap-3">
			{#if rules}
				{#each rules as rule (rule.name)}
					<RuleCard
						{rule}
						{rules}
						runtime={runtimeOf(rule.name)}
						stats={statsOf(rule.name)}
						pending={pending.has(rule.name)}
						onToggle={(enabled) => void setEnabled(rule.name, enabled)}
						onDelete={() => void remove(rule.name)}
					/>
				{/each}
				<a
					href={NEW_RULE_ROUTE}
					class="flex min-h-40 flex-col items-center justify-center gap-2 rounded-lg border border-dashed border-line-strong text-sm text-fg-muted transition-colors hover:border-accent hover:text-accent"
				>
					<IconPlus class="size-6" aria-hidden="true" />
					{t('newRule')}
				</a>
			{:else}
				{#each { length: 3 } as _, index (index)}
					<RuleCardSkeleton />
				{/each}
			{/if}
		</div>
	{/if}
</section>
