<script lang="ts">
	import IconArrowRight from '~icons/lucide/arrow-right';
	import IconBan from '~icons/lucide/ban';
	import IconChevronRight from '~icons/lucide/chevron-right';
	import IconGlobe from '~icons/lucide/globe';
	import IconMoveRight from '~icons/lucide/move-right';
	import IconSplit from '~icons/lucide/split';
	import { t, tOr } from '../../i18n.svelte';
	import { BRANCH_ROLES, EXIT_ROLES, hopTitle, type RouteHop } from '../../rule';
	import { actionTarget, WAY, type RouteOutline } from '../../ruleRoutes';
	import HopRef from '../inspect/HopRef.svelte';
	import ForkTree from './ForkTree.svelte';

	// The routes a way forks into, drawn as the tree they are: a line each, leaving one stem, with
	// its number, what it matches, the hops it goes on through and where it ends, at the target,
	// refused, or at the routes that fork its own way, which hang under it. The connections no route
	// matches are the last line: that of the last route when it has no conditions, and one that
	// leaves where the fork is without it. Where they go on through hops that fork again, those hops
	// are a line, and the lines of that fork follow on the same level: read down, the lines are in
	// the order connections are tried against them, and what matches nothing is the last, once.
	interface Props {
		routes: readonly RouteOutline[];
		// Whether hops come before the fork: with none, what leaves at the fork leaves this machine
		// directly.
		preceded: boolean;
		// Where the stem comes from: `side`, the middle of the left edge, for a fork drawn beside what
		// it forks, or `top`, for one that hangs under it.
		stem?: 'side' | 'top';
		// Whether the connections no route matches are a line of their own while they just leave: not
		// where what the tree hangs on goes on to the target itself.
		rest?: boolean;
	}

	let { routes, preceded, stem = 'top', rest = true }: Props = $props();

	const DIRECT = actionTarget('direct');
	const REJECT = actionTarget('reject');

	// As many values of a condition as read at a glance; the others are counted.
	const SHOWN_VALUES = 4;
	const valuesOf = (values: readonly string[]): string =>
		values.slice(0, SHOWN_VALUES).join(', ') +
		(values.length > SHOWN_VALUES
			? ' ' + t('routing.moreValues', { count: values.length - SHOWN_VALUES })
			: '');
	// The hops of a route in the order connections pass them, as the exit chain shows its own;
	// preceded tells whether hops come before its fork.
	const hopsOf = (entry: RouteOutline, preceded: boolean): RouteHop[] =>
		entry.target === WAY
			? entry.way
					.map((hop, index) => ({
						title: hopTitle(index, entry.way.length, preceded ? BRANCH_ROLES : EXIT_ROLES),
						urls: hop.lb
					}))
					.reverse()
			: [];
	const forksAgain = (entry: RouteOutline) => entry.target === WAY && entry.routes.length > 0;
	// The route of a fork for the connections no other matches, if it has one.
	const othersOf = (routes: readonly RouteOutline[]): RouteOutline | null => {
		const last = routes.at(-1);
		return last && !last.conditions.length ? last : null;
	};
	const actionOf = (target: string) => target.replace(/^action:/, '');
</script>

{#snippet arrow()}
	<IconArrowRight class="size-3.5 shrink-0 text-fg-subtle" aria-hidden="true" />
{/snippet}

<!-- Where a line ends at the target: straight from this machine when no hop came before. -->
{#snippet target(through: boolean)}
	{#if !through}
		<span class="inline-flex items-center gap-1 whitespace-nowrap text-fg" data-branch-direct>
			<IconMoveRight class="size-3.5 shrink-0 text-fg-muted" aria-hidden="true" />
			{t('routing.short.direct')}
		</span>
		{@render arrow()}
	{/if}
	<span class="inline-flex items-center gap-1 whitespace-nowrap text-fg" data-branch-end="target">
		<IconGlobe class="size-3.5 shrink-0 text-fg-muted" aria-hidden="true" />
		{t('target')}
	</span>
{/snippet}

<!-- A route's line: its number, what it matches, then the hops it goes on through and where it ends. That of the connections no route matches says so, or, where they go on to a fork whose lines follow, that they go on. -->
{#snippet line(entry: RouteOutline, kind: 'route' | 'rest' | 'through', preceded: boolean)}
	{@const hops = hopsOf(entry, preceded)}
	<!-- The number keeps a column of its own, so what wraps stays beside it. -->
	<div class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-1.5" data-branch-line>
		<span class="font-mono leading-6 text-fg-subtle">{entry.number}</span>
		<div class="flex min-h-6 min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5">
			{#if kind === 'through'}
				<span>{t(hops.length ? 'routing.goesOn' : 'routing.goesOnFork')}</span>
			{:else if kind === 'rest'}
				<span>{t('routing.others')}</span>
			{:else if entry.conditions.length}
				{#each entry.conditions as piece, at (at)}
					{#if 'op' in piece}
						<span class="text-fg-subtle" data-condition-op={piece.op}>
							{piece.op === 'open' ? '(' : piece.op === 'close' ? ')' : t(`routing.op.${piece.op}`)}
						</span>
					{:else}
						<span class="min-w-0 [overflow-wrap:anywhere]">
							{tOr('routing.kind.' + piece.kind, piece.kind)}
							<span class="font-mono text-fg">{valuesOf(piece.values)}</span>
						</span>
					{/if}
				{/each}
			{:else}
				<span>{t('routing.allConnections')}</span>
			{/if}
			{@render arrow()}
			{#if entry.target === REJECT}
				<span
					class="inline-flex items-center gap-1 whitespace-nowrap text-danger"
					data-branch-end="reject"
				>
					<IconBan class="size-3.5 shrink-0" aria-hidden="true" />
					{t('routing.short.reject')}
				</span>
			{:else if entry.target === DIRECT}
				{@render target(false)}
			{:else if entry.target.startsWith('action:')}
				<!-- An action this interface does not know yet: named as the server names it. -->
				<span class="whitespace-nowrap text-fg" data-branch-end={actionOf(entry.target)}>
					{tOr('routing.short.' + actionOf(entry.target), actionOf(entry.target))}
				</span>
			{:else}
				{#each hops as hop, index (index)}
					<span class="flex min-w-0 items-center gap-x-1.5" data-route-hop>
						{#if index > 0}
							<IconChevronRight class="size-3 shrink-0 text-fg-subtle" aria-hidden="true" />
						{/if}
						<HopRef title={hop.title} urls={hop.urls} />
					</span>
				{/each}
				{#if hops.length}
					{@render arrow()}
				{/if}
				{#if forksAgain(entry)}
					<span class="inline-flex items-center gap-1 whitespace-nowrap" data-branch-end="fork">
						<IconSplit class="size-3.5 shrink-0" aria-hidden="true" />
						{t('routing.title')}
					</span>
				{:else}
					{@render target(preceded || hops.length > 0)}
				{/if}
			{/if}
		</div>
	</div>
	{#if kind !== 'through' && forksAgain(entry)}
		<ForkTree routes={entry.routes} preceded={preceded || hops.length > 0} />
	{/if}
{/snippet}

<!-- The lines of a fork, in the order connections are tried against them. -->
{#snippet lines(routes: readonly RouteOutline[], preceded: boolean)}
	{@const others = othersOf(routes)}
	{#each others ? routes.slice(0, -1) : routes as entry (entry.number)}
		<li data-route-branch={entry.number}>
			{@render line(entry, 'route', preceded)}
		</li>
	{/each}
	{#if others && forksAgain(others)}
		<li data-route-rest={others.number} data-route-through>
			{@render line(others, 'through', preceded)}
		</li>
		{@render lines(others.routes, preceded || others.way.length > 0)}
	{:else if others}
		<li data-route-rest={others.number}>
			{@render line(others, 'rest', preceded)}
		</li>
	{:else if rest}
		<li data-route-rest="">
			<div class="flex min-h-6 min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5" data-branch-line>
				<span>{t('routing.others')}</span>
				{@render arrow()}
				{@render target(preceded)}
			</div>
		</li>
	{/if}
{/snippet}

<ol class="branches text-xs text-fg-muted" class:branches-side={stem === 'side'} data-fork-tree>
	{@render lines(routes, preceded)}
</ol>
