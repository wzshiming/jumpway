<script lang="ts">
	import type { Snippet } from 'svelte';
	import IconArrowRight from '~icons/lucide/arrow-right';
	import IconBan from '~icons/lucide/ban';
	import IconEllipsis from '~icons/lucide/ellipsis';
	import IconForward from '~icons/lucide/forward';
	import IconGlobe from '~icons/lucide/globe';
	import IconMoveRight from '~icons/lucide/move-right';
	import IconServer from '~icons/lucide/server';
	import { t, tOr } from '../../i18n.svelte';
	import { list } from '../../list';
	import { connectionsOn, nonePath, routePath, routeStatsOf } from '../../routeStats';
	import { statsRoute } from '../../routes';
	import { actionTarget, ruleOf, WAY, type RouteOutline } from '../../ruleRoutes';
	import type { RuleStats } from '../../types';
	import ConditionsLine from '../rules/ConditionsLine.svelte';
	import HopDetail from './HopDetail.svelte';
	import RouteTimeline from './RouteTimeline.svelte';
	import TimelineStage from './TimelineStage.svelte';
	import TrafficDetail from './TrafficDetail.svelte';

	// The routes a rule's forward way forks into on the statistics page, as the timeline of the way
	// before them goes on: a line each off the stem, read down as that way is. A route says what it
	// matches with the traffic of the connections that took it, then the hops it goes on through,
	// each with its own, and where it ends: at the target, with a link to the connections there now,
	// refused, at another rule, or at the routes that fork its way again, which hang under it.
	interface Props {
		rule: string;
		entry: RuleStats | null;
		routes: readonly RouteOutline[];
		// The path of the route whose way these routes fork, '' for the rule's own way.
		fork?: string;
		// Whether hops come before the fork: with none, what leaves at it leaves this machine.
		preceded: boolean;
		// The index of the first hop of the way of each route, by its number, as the server counts it.
		hops: ReadonlyMap<string, number>;
	}

	let { rule, entry, routes, fork = '', preceded, hops }: Props = $props();

	const DIRECT = actionTarget('direct');
	const REJECT = actionTarget('reject');

	const live = $derived(list(entry?.connections));
	// The route of the connections no other matches, the last when it has no conditions; without one
	// they leave where the fork is, a line of their own.
	const others = $derived.by(() => {
		const last = routes.at(-1);
		return last && !last.conditions.length ? last : null;
	});
	const connectionsHref = (path: string) => statsRoute('connections', rule, path);
	// The hops of a route as connections pass them: the last of its way is dialed first.
	const hopsOf = (route: RouteOutline) => {
		const first = hops.get(route.number);
		if (first === undefined || route.target !== WAY) return [];
		return route.way.map((hop, at) => ({ index: first + at, urls: hop.lb })).reverse();
	};
	const forksAgain = (route: RouteOutline) => route.target === WAY && route.routes.length > 0;
</script>

<!-- Where the connections of a line end at the target: how many of them are open now, which the connections page lists. -->
{#snippet target(path: string, direct: boolean)}
	{@const open = connectionsOn(live, path).length}
	<TimelineStage connected={false} data-route-end={direct ? 'direct' : 'target'}>
		{#snippet marker()}
			{#if direct}
				<IconMoveRight class="size-3.5" aria-hidden="true" />
			{:else}
				<IconGlobe class="size-3.5" aria-hidden="true" />
			{/if}
		{/snippet}
		<p class="flex items-center gap-1 text-xs text-fg-muted">
			{#if direct}
				{t('routing.short.direct')}
				<IconArrowRight class="size-3 shrink-0" aria-hidden="true" />
			{/if}
			{t('target')}
		</p>
		{#if open}
			<a href={connectionsHref(path)} class="text-[13px] text-link hover:underline" data-route-live>
				{t('connectionCount', { count: open })}
			</a>
		{:else}
			<p class="text-[13px] text-fg-muted" data-route-live>
				{t(routeStatsOf(entry?.routes, path)?.total ? 'noConnections' : 'noTargets')}
			</p>
		{/if}
	</TimelineStage>
{/snippet}

<!-- What a line matches, with the traffic of the connections that took it. -->
{#snippet head(number: string, path: string, connected: boolean, label: Snippet)}
	<TimelineStage {connected} data-route-head>
		{#snippet marker()}
			{#if number}
				<span class="font-mono text-[10px] leading-none">{number}</span>
			{:else}
				<IconEllipsis class="size-3.5" aria-hidden="true" />
			{/if}
		{/snippet}
		<p class="flex min-w-0 flex-wrap items-center gap-x-1.5 text-xs text-fg-muted">
			<span class="sr-only">{number ? t('routing.routeTitle', { number }) : ''}</span>
			{@render label()}
		</p>
		<div class="mt-2">
			<TrafficDetail
				stats={routeStatsOf(entry?.routes, path)}
				connectionsHref={connectionsHref(path)}
				compact
			/>
		</div>
	</TimelineStage>
{/snippet}

<ol class="branches route-branches min-w-0" data-routes={fork || 'root'}>
	{#each routes as route (route.number)}
		{@const path = routePath(route.number)}
		{@const through = hopsOf(route)}
		<li data-route={route.number} data-route-path={path}>
			<ol class="space-y-4 text-sm">
				{#snippet label()}
					{#if route === others}
						<span>{t('routing.others')}</span>
					{:else}
						<ConditionsLine conditions={route.conditions} />
					{/if}
				{/snippet}
				{@render head(route.number, path, true, label)}
				{#each through as hop (hop.index)}
					<TimelineStage connected data-route-hop={hop.index}>
						{#snippet marker()}
							<IconServer class="size-3.5" aria-hidden="true" />
						{/snippet}
						<p class="text-xs text-fg-muted">{t('hop', { number: hop.index + 1 })}</p>
						<HopDetail {entry} stage={{ role: 'forward', index: hop.index, urls: hop.urls }} />
					</TimelineStage>
				{/each}
				{#if forksAgain(route)}
					<!-- Its routes turn off the line that comes down through it. -->
					<li class="ml-3">
						<RouteTimeline
							{rule}
							{entry}
							routes={route.routes}
							fork={path}
							preceded={preceded || through.length > 0}
							{hops}
						/>
					</li>
				{:else if route.target === REJECT}
					<TimelineStage connected={false} data-route-end="reject">
						{#snippet marker()}
							<IconBan class="size-3.5 text-danger" aria-hidden="true" />
						{/snippet}
						<p class="text-[13px] text-danger">{t('routing.short.reject')}</p>
					</TimelineStage>
				{:else if ruleOf(route.target) !== null}
					{@const handed = ruleOf(route.target) ?? ''}
					<TimelineStage connected={false} data-route-end="rule">
						{#snippet marker()}
							<IconForward class="size-3.5" aria-hidden="true" />
						{/snippet}
						<a href={statsRoute('stats', handed)} class="text-[13px] text-link hover:underline">
							{t('routing.toRule', { rule: handed })}
						</a>
					</TimelineStage>
				{:else if route.target.startsWith('action:') && route.target !== DIRECT}
					<!-- An action this interface does not know yet: named as the server names it. -->
					{@const action = route.target.replace(/^action:/, '')}
					<TimelineStage connected={false} data-route-end={action}>
						{#snippet marker()}
							<IconGlobe class="size-3.5" aria-hidden="true" />
						{/snippet}
						<p class="text-[13px] text-fg">{tOr('routing.short.' + action, action)}</p>
					</TimelineStage>
				{:else}
					{@render target(path, route.target === DIRECT && (preceded || through.length > 0))}
				{/if}
			</ol>
		</li>
	{/each}
	{#if !others}
		{@const path = nonePath(fork)}
		<li data-route-rest={path}>
			<ol class="space-y-4 text-sm">
				{#snippet label()}
					<span>{t('routing.others')}</span>
				{/snippet}
				{@render head('', path, true, label)}
				{@render target(path, false)}
			</ol>
		</li>
	{/if}
</ol>
