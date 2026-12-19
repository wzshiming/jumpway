<script lang="ts">
	import { onMount, tick, untrack } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { errorMessage } from '../lib/api';
	import ListBody from '../lib/components/stats/ListBody.svelte';
	import ListControls from '../lib/components/stats/ListControls.svelte';
	import StatsToolbar from '../lib/components/stats/StatsToolbar.svelte';
	import IconX from '~icons/lucide/x';
	import Button from '../lib/components/ui/Button.svelte';
	import IconButton from '../lib/components/ui/IconButton.svelte';
	import ErrorBanner from '../lib/components/ui/ErrorBanner.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import {
		CONNECTION_PAGE_SIZE,
		CONNECTION_SORT_KEYS,
		DEFAULT_CONNECTION_SORT,
		connectionSortLabel,
		currentConnections,
		filterConnections,
		networkCounts,
		sortConnections,
		type ConnectionSort
	} from '../lib/connections';
	import { expandedRows } from '../lib/expanded.svelte';
	import { retainFocus } from '../lib/focus.svelte';
	import { t } from '../lib/i18n.svelte';
	import { router } from '../lib/router.svelte';
	import { routeName, tookRoute } from '../lib/routeStats';
	import { statsRoute } from '../lib/routes';
	import { disconnectConnection, stats } from '../lib/stats.svelte';
	import { toasts } from '../lib/toast.svelte';
	import { list } from '../lib/list';
	import type { Network } from '../lib/types';
	import ConnectionItem from './connections/ConnectionItem.svelte';

	onMount(() => stats.subscribe());

	const route = $derived(router.route);
	let rule = $state('');
	let query = $state('');
	let network = $state<Network | ''>('');
	let sort = $state<ConnectionSort>(DEFAULT_CONNECTION_SORT);
	let limit = $state(CONNECTION_PAGE_SIZE);
	let listElement = $state<HTMLElement | null>(null);
	// Connection ids whose DELETE is in flight; only their own button is disabled.
	const pending = new SvelteSet<number>();
	// Expanded connection ids; kept across polls.
	const expanded = expandedRows<number>();

	// ?rule= owns the selection: it seeds it and follows Back/Forward without remounting.
	$effect(() => {
		const selected = route.rule;
		untrack(() => {
			if (selected !== rule) rule = selected;
		});
	});

	function selectRule(value: string) {
		rule = value;
		void router.navigate(statsRoute('connections', value), { replace: true });
	}

	// Another rule or query is another list and starts at its first page; a re-sort keeps the rows.
	$effect.pre(() => {
		void rule;
		void query;
		void network;
		untrack(() => {
			limit = CONNECTION_PAGE_SIZE;
		});
	});

	const all = $derived(currentConnections(stats.data?.rules));
	// ?route= narrows the connections of the rule to those that took a route of it.
	const branch = $derived(rule ? route.branch : null);
	const filtered = $derived(
		filterConnections(all, rule, query, network).filter(
			(connection) => branch === null || tookRoute(connection.route, branch)
		)
	);
	const counts = $derived(networkCounts(filtered));
	const sorted = $derived(sortConnections(filtered, sort));
	const shown = $derived(sorted.slice(0, limit));
	const filtering = $derived(
		rule !== '' || network !== '' || query.trim() !== '' || branch !== null
	);

	retainFocus('[data-connection]', () => shown);
	// A rule named by the query stays selectable even when the snapshot does not know it.
	const ruleNames = $derived.by(() => {
		const names = list(stats.data?.rules).map((entry) => entry.name);
		if (rule && !names.includes(rule)) names.push(rule);
		return names;
	});

	async function showMore() {
		const first = sorted[shown.length].id;
		limit += CONNECTION_PAGE_SIZE;
		await tick();
		// The button leaves with the last page: reading continues from the first row it revealed.
		if (sorted.length <= shown.length)
			listElement
				?.querySelector<HTMLElement>(`[data-connection="${first}"] [data-header-toggle]`)
				?.focus();
	}

	async function disconnect(id: number) {
		if (pending.has(id)) return;
		pending.add(id);
		try {
			await disconnectConnection(id);
			toasts.success(t('disconnected'));
		} catch (reason) {
			toasts.error(errorMessage(reason));
		} finally {
			pending.delete(id);
		}
	}
</script>

<PageHeader
	title={t('page.connections')}
	description={t('desc.page.connections')}
	help={t('help.page.connections')}
>
	<StatsToolbar />
</PageHeader>

<section aria-label={t('connections')} aria-busy={!stats.data && !stats.error}>
	{#if stats.error}
		<ErrorBanner error={stats.error} onretry={() => stats.refresh()} />
	{/if}
	<ListControls bind:query bind:sort sortKeys={CONNECTION_SORT_KEYS} labelFor={connectionSortLabel}>
		{#snippet leading()}
			<select
				id="connections-rule"
				class="input w-auto max-w-[14rem]"
				aria-label={t('ruleLabel')}
				bind:value={rule}
				onchange={(event) => selectRule(event.currentTarget.value)}
			>
				<option value="">{t('allRules')}</option>
				{#each ruleNames as name (name)}
					<option value={name}>{name}</option>
				{/each}
			</select>
			<select
				id="connections-network"
				class="input w-auto"
				aria-label={t('network')}
				bind:value={network}
			>
				<option value="">{t('allNetworks')}</option>
				<option value="tcp">TCP</option>
				<option value="udp">UDP</option>
			</select>
			{#if branch !== null}
				<!-- The route the list was opened for, until it is cleared. -->
				<span
					class="inline-flex h-8 items-center gap-1 rounded-md border border-line bg-surface pr-1 pl-2.5 text-sm text-fg"
					data-route-filter={branch}
				>
					{routeName(branch)}
					<IconButton
						label={t('clearRouteFilter')}
						onclick={() => void router.navigate(statsRoute('connections', rule), { replace: true })}
					>
						<IconX class="size-3.5" aria-hidden="true" />
					</IconButton>
				</span>
			{/if}
		{/snippet}
		{#snippet trailing()}
			<p class="text-sm text-fg-muted tabular-nums" data-connection-count>
				{filtering
					? t('filteredConnections', { count: filtered.length, total: all.length })
					: t('connectionCount', { count: all.length })}
			</p>
			{#if filtered.length > 0}
				<p class="text-sm whitespace-nowrap text-fg-muted tabular-nums" data-network-counts>
					{t('networkCounts', counts)}
				</p>
			{/if}
		{/snippet}
	</ListControls>
	<ListBody
		items={stats.data ? shown : null}
		failed={!!stats.error}
		key={(connection) => connection.id}
		empty={t('noConnections')}
		onclear={all.length && filtering
			? () => {
					query = '';
					network = '';
					if (rule) selectRule('');
				}
			: undefined}
		bind:element={listElement}
	>
		{#snippet children(connection)}
			<ConnectionItem
				{connection}
				expanded={expanded.has(connection.id)}
				pending={pending.has(connection.id)}
				ontoggle={expanded.toggle}
				ondisconnect={disconnect}
			/>
		{/snippet}
	</ListBody>
	{#if sorted.length > shown.length}
		<div class="mt-3 flex flex-wrap items-center gap-x-4 gap-y-2" data-connections-more>
			<p class="text-sm text-fg-muted">
				{t('showingConnections', { shown: shown.length, total: sorted.length })}
			</p>
			<Button variant="secondary" onclick={() => void showMore()}>
				{t('showMoreConnections', {
					count: Math.min(CONNECTION_PAGE_SIZE, sorted.length - shown.length)
				})}
			</Button>
		</div>
	{/if}
</section>
