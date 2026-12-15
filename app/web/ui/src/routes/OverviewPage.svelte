<script lang="ts">
	import { onMount } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import IconPlus from '~icons/lucide/plus';
	import { ApiError, configsApi, errorMessage, isAborted } from '../lib/api';
	import { busy } from '../lib/busy.svelte';
	import Banner from '../lib/components/ui/Banner.svelte';
	import Button from '../lib/components/ui/Button.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import { confirm } from '../lib/confirm';
	import { t } from '../lib/i18n.svelte';
	import { NEW_RULE_ROUTE } from '../lib/routes';
	import { stats } from '../lib/stats.svelte';
	import { status } from '../lib/status.svelte';
	import { toasts } from '../lib/toast.svelte';
	import { list, type Rule } from '../lib/types';
	import KpiStrip from './overview/KpiStrip.svelte';
	import RuleCard from './overview/RuleCard.svelte';
	import RuleCardSkeleton from './overview/RuleCardSkeleton.svelte';

	let rules = $state.raw<Rule[] | null>(null);
	let error = $state.raw<unknown>(null);
	let loading = $state(false);
	let controller: AbortController | null = null;
	// Names with a write or a delete question in flight; only their own switch and Delete wait.
	const pending = new SvelteSet<string>();
	// Aborted when the page is left: a re-read still in flight then never becomes a write.
	const scope = new AbortController();

	function load() {
		controller?.abort();
		const own = new AbortController();
		controller = own;
		loading = true;
		error = null;
		configsApi
			.listRules(own.signal)
			.then(
				(value) => {
					if (controller === own) rules = list(value);
				},
				(reason: unknown) => {
					if (controller === own && !isAborted(reason)) error = reason;
				}
			)
			.finally(() => {
				if (controller !== own) return;
				controller = null;
				loading = false;
			});
	}

	onMount(() => {
		load();
		const unsubscribe = stats.subscribe();
		return () => {
			scope.abort();
			controller?.abort();
			controller = null;
			unsubscribe();
		};
	});

	// What the backend now stores replaces the overview's copy; after unmount nothing is touched.
	function adopt(stored: Rule) {
		if (scope.signal.aborted || !rules) return;
		rules = rules.map((rule) => (rule.name === stored.name ? stored : rule));
		void status.refresh();
		// A list read still open was asked before this write: its answer may predate it, so ask again.
		if (controller) load();
	}

	async function setEnabled(name: string, enabled: boolean) {
		if (pending.has(name)) return;
		pending.add(name);
		try {
			// Re-read first so fields hidden from this page are written back as they are now.
			let latest: Rule;
			try {
				latest = await configsApi.getRule(name, scope.signal);
			} catch (reason) {
				if (!scope.signal.aborted && !isAborted(reason)) toasts.error(errorMessage(reason));
				return;
			}
			// A read that outlived the abort still answers after the page is left: too late to write.
			if (scope.signal.aborted) return;
			const { disabled: _, ...rest } = latest;
			const next: Rule = enabled ? rest : { ...rest, disabled: true };
			let applied = true;
			try {
				await busy.run(() => configsApi.updateRule(name, next));
			} catch (reason) {
				if (reason instanceof ApiError && reason.saved) {
					applied = false;
					toasts.warning(errorMessage(reason));
				} else if (reason instanceof ApiError && reason.unreachable) {
					// The answer was lost: the stored rule, if it can be read, is the only truth.
					toasts.warning(t('saveUncertain'));
					if (scope.signal.aborted) return;
					try {
						adopt(await configsApi.getRule(name, scope.signal));
					} catch {
						// Still unreachable; the switch keeps showing the last known state.
					}
					return;
				} else {
					toasts.error(errorMessage(reason));
					return;
				}
			}
			adopt(next);
			if (applied) toasts.success(t('saved'));
		} finally {
			pending.delete(name);
		}
	}

	async function remove(name: string) {
		if (pending.has(name)) return;
		pending.add(name);
		try {
			const ok = await confirm({
				message: t('confirmDeleteRule', { name }),
				confirmLabel: t('deleteRule'),
				danger: true
			});
			// The page may have been left while the question was open: then nothing is deleted.
			if (!ok || scope.signal.aborted) return;
			let applied = true;
			try {
				await busy.run(() => configsApi.deleteRule(name));
			} catch (reason) {
				if (reason instanceof ApiError && reason.saved) {
					applied = false;
					toasts.warning(errorMessage(reason));
				} else if (reason instanceof ApiError && reason.unreachable) {
					toasts.warning(t('saveUncertain'));
					if (!scope.signal.aborted) load();
					return;
				} else {
					toasts.error(errorMessage(reason));
					return;
				}
			}
			if (applied) toasts.success(t('deleted'));
			if (scope.signal.aborted || !rules) return;
			rules = rules.filter((rule) => rule.name !== name);
			void status.refresh();
			load();
		} finally {
			pending.delete(name);
		}
	}

	const runtimeRules = $derived(list(status.data?.rules));
	const runtimeOf = (name: string) => runtimeRules.find((rule) => rule.name === name) ?? null;
	const statsOf = (name: string) =>
		list(stats.data?.rules).find((rule) => rule.name === name)?.stats ?? null;
</script>

<PageHeader title={t('page.overview')} description={t('desc.page.overview')} />

<KpiStrip {rules} />

<!-- @container: the grid fills 18rem columns into the width beside the sidebar, not the viewport. -->
<section class="@container pt-5" aria-label={t('rules')} aria-busy={loading}>
	{#if error}
		<Banner kind="error" title={errorMessage(error)} message={null}>
			<Button variant="secondary" onclick={load}>{t('retry')}</Button>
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
