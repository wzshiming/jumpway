<script module lang="ts">
	// A hop stage as handed to the optional `hop` snippet.
	export interface HopStage {
		role: 'listen' | 'forward';
		index: number;
		urls: readonly string[];
	}
</script>

<script lang="ts">
	import type { Snippet } from 'svelte';
	import IconArrowRight from '~icons/lucide/arrow-right';
	import IconGlobe from '~icons/lucide/globe';
	import IconSplit from '~icons/lucide/split';
	import IconLaptop from '~icons/lucide/laptop';
	import IconMoveRight from '~icons/lucide/move-right';
	import IconServer from '~icons/lucide/server';
	import IconUsers from '~icons/lucide/users';
	import { t } from '../../i18n.svelte';
	import Address from '../inspect/Address.svelte';
	import ProxyRef from '../inspect/ProxyRef.svelte';
	import { stageTitle } from '../../rule';
	import type { RouteOutline } from '../../ruleRoutes';
	import type { WayHop } from '../../types';
	import ForkTree from './ForkTree.svelte';

	// Read-only: clients → listen hops (configured order) → this machine → exit hops (dialed first) → target.
	// Where routes fork the forward way the flow is no one line: after the exit hops it parts into a
	// line a route, each to where it ends.
	interface Props {
		listenWay: readonly WayHop[];
		forwardWay: readonly WayHop[];
		target: string;
		// Listen address; shown on the clients' side when a remote hop binds it.
		address: string;
		// `flow` boxes the stages in one wrapping row; `timeline` stacks them for detailed content.
		layout?: 'flow' | 'timeline';
		// Replaces the plain URL list of a hop stage, e.g. with live statistics.
		hop?: Snippet<[HopStage]>;
		// The routes that fork the forward way after its hops, for the `flow` layout to draw as the tree
		// they are, in place of the one target.
		fork?: readonly RouteOutline[];
		// How many routes fork the forward way after its hops; with some the fork is a stage of its own
		// in the `timeline` layout.
		forks?: number;
		// What the fork stage shows under its count, e.g. the hops of the routes.
		forkDetail?: Snippet;
		// Replaces the target address line.
		targetDetail?: Snippet;
		targetTitle?: string;
		// For a draft being edited: how long its addresses must stay unchanged before their tags
		// look them up.
		lookupDelay?: number;
	}

	let {
		listenWay,
		forwardWay,
		target,
		address,
		layout = 'flow',
		hop,
		fork,
		forks = 0,
		forkDetail,
		targetDetail,
		targetTitle,
		lookupDelay = 0
	}: Props = $props();

	interface Stage {
		key: string;
		title: string;
		detail: string | null;
		urls: readonly string[];
		hop: HopStage | null;
		// The detail is a word standing in for a missing address, not one to look up.
		placeholder?: boolean;
	}

	// Whether the flow parts into the lines of its routes.
	const tree = $derived(layout === 'flow' && !!fork?.length);

	const stages = $derived.by((): Stage[] => {
		const remote = listenWay.length > 0;
		const listen = listenWay.map((entry, index) => ({
			key: 'listen-' + index,
			title: stageTitle(index, listenWay.length, 'listen'),
			detail: null,
			urls: entry.lb,
			hop: { role: 'listen' as const, index, urls: entry.lb }
		}));
		const exit = forwardWay
			.map((entry, index) => ({
				key: 'forward-' + index,
				title: stageTitle(index, forwardWay.length, 'forward'),
				detail: null,
				urls: entry.lb,
				hop: { role: 'forward' as const, index, urls: entry.lb }
			}))
			.reverse();
		return [
			{ key: 'clients', title: t('clients'), detail: remote ? address : null, urls: [], hop: null },
			...listen,
			{
				key: 'local',
				title: t('thisMachine'),
				detail: remote ? null : address,
				urls: [],
				hop: null
			},
			// A way with no hops that forks is not direct: its routes say where each connection goes.
			...(exit.length
				? exit
				: tree
					? []
					: [{ key: 'direct', title: t('directStage'), detail: null, urls: [], hop: null }]),
			...(forks && !tree
				? [
						{
							key: 'fork',
							title: t('routing.title'),
							detail: forks === 1 ? t('routing.countOne') : t('routing.count', { count: forks }),
							placeholder: true,
							urls: [],
							hop: null
						}
					]
				: []),
			// Each line of the tree ends where its connections do.
			...(tree
				? []
				: [
						{
							key: 'target',
							title: targetTitle ?? t('target'),
							detail: target || t('chainTarget'),
							placeholder: !target,
							urls: [],
							hop: null
						}
					])
		];
	});
</script>

{#snippet content(stage: Stage)}
	<p class="text-xs text-fg-muted">{stage.title}</p>
	{#if stage.key === 'target' && targetDetail}
		{@render targetDetail()}
	{:else if stage.key === 'fork'}
		<p class="text-[13px] text-fg">{stage.detail}</p>
		{#if forkDetail}
			{@render forkDetail()}
		{/if}
	{:else if stage.detail && stage.placeholder}
		<p class="font-mono text-[13px] break-all text-fg">{stage.detail}</p>
	{:else if stage.detail}
		<p class="text-[13px] text-fg"><Address address={stage.detail} delay={lookupDelay} /></p>
	{/if}
	{#if stage.hop && hop}
		{@render hop(stage.hop)}
	{:else if stage.urls.length}
		<ul class="space-y-0.5">
			{#each stage.urls as url, position (position)}
				<li class="text-[13px] text-fg"><ProxyRef {url} delay={lookupDelay} /></li>
			{/each}
		</ul>
	{/if}
{/snippet}

{#snippet marker(stage: Stage)}
	{#if stage.key === 'clients'}
		<IconUsers class="size-3.5" aria-hidden="true" />
	{:else if stage.key === 'local'}
		<IconLaptop class="size-3.5" aria-hidden="true" />
	{:else if stage.key === 'direct'}
		<IconMoveRight class="size-3.5" aria-hidden="true" />
	{:else if stage.key === 'fork'}
		<IconSplit class="size-3.5" aria-hidden="true" />
	{:else if stage.key === 'target'}
		<IconGlobe class="size-3.5" aria-hidden="true" />
	{:else}
		<IconServer class="size-3.5" aria-hidden="true" />
	{/if}
{/snippet}

{#if layout === 'timeline'}
	<ol class="space-y-4 text-sm" aria-label={t('chain')}>
		{#each stages as stage, index (stage.key)}
			<li class="relative flex gap-3" data-stage={stage.key}>
				<span
					class="mt-px flex size-6 shrink-0 items-center justify-center rounded-full border bg-surface {stage.key ===
					'local'
						? 'border-accent text-accent'
						: 'border-line-strong text-fg-muted'}"
					aria-hidden="true"
				>
					{@render marker(stage)}
				</span>
				{#if index < stages.length - 1}
					<span class="absolute top-7 -bottom-4 left-3 w-px bg-line" aria-hidden="true"></span>
				{/if}
				<div class="min-w-0 flex-1 pt-0.5">
					{@render content(stage)}
				</div>
			</li>
		{/each}
	</ol>
{:else}
	<ol class="flex flex-wrap items-center gap-y-2 text-sm" aria-label={t('chain')}>
		{#each stages as stage, index (stage.key)}
			<li class="flex min-w-0 items-center" data-stage={stage.key}>
				{#if index > 0}
					<IconArrowRight class="mx-1.5 size-4 shrink-0 text-fg-subtle" aria-hidden="true" />
				{/if}
				<div class="min-w-0 rounded-md border border-line bg-surface px-2.5 py-1.5">
					{@render content(stage)}
				</div>
			</li>
		{/each}
		{#if tree && fork}
			<!-- Beside the stages while there is room, and under them when there is not: the lines part from the fork either way. -->
			<li class="flex min-w-0 flex-[1_1_22rem] items-center" data-stage="fork">
				<IconArrowRight class="mx-1.5 size-4 shrink-0 text-fg-subtle" aria-hidden="true" />
				<span
					class="flex size-6 shrink-0 items-center justify-center rounded-full border border-line-strong bg-surface text-fg-muted"
					title={t('routing.title')}
				>
					<IconSplit class="size-3.5" aria-hidden="true" />
					<span class="sr-only">{t('routing.title')}</span>
				</span>
				<span class="w-3 shrink-0 border-t border-line-strong" aria-hidden="true"></span>
				<ForkTree routes={fork} preceded={forwardWay.length > 0} stem="side" />
			</li>
		{/if}
	</ol>
{/if}
