<script lang="ts">
	import { tick } from 'svelte';
	import IconArrowRight from '~icons/lucide/arrow-right';
	import IconBan from '~icons/lucide/ban';
	import IconGlobe from '~icons/lucide/globe';
	import IconLaptop from '~icons/lucide/laptop';
	import IconPlus from '~icons/lucide/plus';
	import IconSplit from '~icons/lucide/split';
	import { tooltip } from '../../actions/tooltip.svelte';
	import { schemeOf } from '../../format';
	import { t, tOr } from '../../i18n.svelte';
	import { BRANCH_ROLES, EXIT_ROLES, hopHost, hopTitle } from '../../rule';
	import type { DraftErrors, HopDraft } from '../../ruleEditor';
	import {
		actionTarget,
		HERE,
		hopInvalid,
		legOf,
		restOf,
		routeInvalid,
		routeNumber,
		splitRouteValues,
		WAY,
		type Found,
		type Leg,
		type Picked,
		type RouteDraft
	} from '../../ruleRoutes';
	import HelpTip from '../ui/HelpTip.svelte';

	// The forward way of a rule as the tree it is, and what it is edited on: one line a way, left to
	// right as connections pass it, from this machine through the hops of the rule, and under each
	// way that forks a line a route, with what it matches, the hops it goes on through and where it
	// ends. Every hop, every route and the branch of the connections no route matches is picked
	// here, to be edited beside the map, one at a time; nothing is edited in it. A plus on a line
	// adds there: a hop, or a fork. Read down, the lines of a fork are in the order connections are
	// tried against them: where the connections no route matches go on through hops and fork again,
	// those hops and the routes after them follow on the same level, so that the rest of a line is
	// its last row, once.
	interface Props {
		hops: HopDraft[];
		routes: RouteDraft[];
		// Marks what does not read: errors.urls by UrlDraft.id, errors.routeValues by ConditionDraft.id.
		errors: DraftErrors;
		// A proxy rule forks its way; a forward has one target and one way to it.
		forks: boolean;
		// The target of a forward, shown where its way ends.
		target: string;
		// What is being edited.
		found: Found | null;
		// Picks a hop, a route or the rest of a fork; `target` when it is how it goes on that is asked for.
		onpick: (picked: Picked, part?: 'target') => void;
		// Adds a hop to a leg after `gap` of its hops, as connections pass them.
		onaddhop: (leg: Leg, gap: number) => void;
		// Forks a leg there; after its last hop, where it forks already, that adds a route.
		onfork: (leg: Leg, gap: number) => void;
	}

	let { hops, routes, errors, forks, target, found, onpick, onaddhop, onfork }: Props = $props();

	const DIRECT = actionTarget('direct');
	const REJECT = actionTarget('reject');
	const NONE: RouteDraft[] = [];

	const trunk = $derived<Leg>({
		owner: null,
		number: '',
		hops,
		routes: forks ? routes : NONE,
		preceded: false
	});

	// The place on a line whose offers are open: what a plus adds there is chosen beside it.
	let open = $state<string | null>(null);

	const ownerKey = (leg: Leg) => (leg.owner ? `route-${leg.owner.id}` : 'exit');
	const gapId = (leg: Leg, gap: number) => `${ownerKey(leg)}-gap-${gap}`;
	const addId = (leg: Leg) => (leg.owner ? `route-${leg.owner.id}-add-route` : 'routes-add');
	const restKey = (leg: Leg) => leg.owner?.id ?? null;

	const isHop = (hop: HopDraft) => found?.kind === 'hop' && found.hop.id === hop.id;
	const isRoute = (route: RouteDraft) => found?.kind === 'route' && found.route.id === route.id;
	const isRest = (leg: Leg) => found?.kind === 'rest' && restKey(found.leg) === restKey(leg);

	// What a plus adds after: the hop before it, or what its way begins at.
	const gapLabel = (leg: Leg, gap: number) =>
		gap > 0
			? t('routing.addAfterHop', { number: leg.hops.length - gap + 1 })
			: !leg.owner
				? t('routing.addAfterLocal')
				: leg.owner.conditions.length
					? t('routing.addAtStart', { number: leg.number })
					: t('routing.addAtRestStart');

	// As many values of a condition as read at a glance; the others are counted.
	const SHOWN_VALUES = 4;
	const valuesOf = (value: string): string => {
		const values = splitRouteValues(value);
		return (
			values.slice(0, SHOWN_VALUES).join(', ') +
			(values.length > SHOWN_VALUES
				? ' ' + t('routing.moreValues', { count: values.length - SHOWN_VALUES })
				: '')
		);
	};
	const actionOf = (way: string) => way.replace(/^action:/, '');
	// Where a line ends: at the target, or by the action that takes its connections.
	const endOf = (way: string) => (way.startsWith('action:') ? actionOf(way) : 'target');

	async function focus(id: string) {
		await tick();
		document.getElementById(id)?.focus();
	}

	// The way of a forward does not fork: there a plus adds a hop, and nothing is to choose.
	function toggle(leg: Leg, gap: number) {
		if (!forks) return onaddhop(leg, gap);
		const id = gapId(leg, gap);
		open = open === id ? null : id;
		if (open) void focus(id + '-hop');
	}

	function choose(add: () => void) {
		open = null;
		add();
	}

	function leave(event: KeyboardEvent, id: string) {
		if (event.key !== 'Escape' || open !== id) return;
		event.stopPropagation();
		open = null;
		void focus(id);
	}

	// The offers of a place close when something else is pressed. Not when focus leaves them: a
	// browser that does not focus a pressed button would close them under the press.
	$effect(() => {
		if (open === null) return;
		const close = (event: PointerEvent) => {
			if (!(event.target instanceof Element) || !event.target.closest('[data-gap-open]'))
				open = null;
		};
		document.addEventListener('pointerdown', close);
		return () => document.removeEventListener('pointerdown', close);
	});
</script>

{#snippet arrow()}
	<IconArrowRight class="size-3.5 shrink-0 text-fg-subtle" aria-hidden="true" />
{/snippet}

<!-- A place on a line: after this machine, after a hop, or where the way of a route begins. Where
     the way of the rest of a fork begins, a fork is one more route of that fork: before adds it. -->
{#snippet gap(leg: Leg, position: number, before: (() => void) | null)}
	{@const beside = position === 0 ? before : null}
	{@const id = gapId(leg, position)}
	{@const label = gapLabel(leg, position)}
	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<span
		class="inline-flex items-center gap-1"
		data-gap={position}
		data-gap-open={open === id ? '' : undefined}
		onkeydown={(event) => leave(event, id)}
	>
		<button
			type="button"
			{id}
			class="way-gap"
			aria-label={label}
			aria-expanded={forks ? open === id : undefined}
			onclick={() => toggle(leg, position)}
			use:tooltip={label}
		>
			<IconPlus class="size-3" aria-hidden="true" />
		</button>
		{#if open === id}
			<span
				class="inline-flex flex-wrap items-center gap-1 rounded-md border border-dashed border-line-strong p-0.5"
				role="group"
				aria-label={label}
				data-gap-offers
			>
				<button
					type="button"
					id="{id}-hop"
					class="btn btn-ghost h-6 px-2 text-xs"
					onclick={() => choose(() => onaddhop(leg, position))}
				>
					<IconPlus class="size-3.5" aria-hidden="true" />
					{t('addHop')}
				</button>
				<button
					type="button"
					id="{id}-fork"
					class="btn btn-ghost h-6 px-2 text-xs"
					onclick={() => choose(beside ?? (() => onfork(leg, position)))}
				>
					<IconSplit class="size-3.5" aria-hidden="true" />
					{beside || (position === leg.hops.length && leg.routes.length)
						? t('routing.add')
						: t('routing.splitHere')}
				</button>
			</span>
		{/if}
	</span>
	{@render arrow()}
{/snippet}

<!-- A hop: the host of its first server, the protocol, and how many more servers balance it. -->
{#snippet chip(leg: Leg, hop: HopDraft, index: number)}
	{@const urls = hop.urls.map((url) => url.value.trim()).filter(Boolean)}
	{@const title = hopTitle(index, leg.hops.length, leg.preceded ? BRANCH_ROLES : EXIT_ROLES)}
	{@const schemes = [...new Set(urls.map(schemeOf).filter(Boolean))].join('/')}
	{@const invalid = hopInvalid(hop, errors)}
	<button
		type="button"
		id="map-hop-{hop.id}"
		class="way-node"
		aria-current={isHop(hop) ? 'true' : undefined}
		data-hop={index + 1}
		data-invalid={invalid ? '' : undefined}
		onclick={() => onpick({ kind: 'hop', id: hop.id })}
		use:tooltip={title}
	>
		<span class="sr-only">{title}</span>
		{#if urls.length}
			<span class="min-w-0 truncate font-mono text-[12px] text-fg">{hopHost(urls[0])}</span>
			<span class="tag shrink-0 text-fg-muted">
				{schemes || '?'}{#if urls.length > 1}{' '}+{urls.length - 1}{/if}
			</span>
		{:else}
			<span class="text-fg-subtle italic">{t('routing.blankHop')}</span>
		{/if}
		{#if invalid}
			<span class="sr-only">{t('routing.needsFixing')}</span>
		{/if}
	</button>
{/snippet}

<!-- The hops of a way, as connections pass them, each behind a place to add at, and what comes after them behind the last. A line breaks before such a place, never between an arrow and what it points at. -->
{#snippet chain(leg: Leg, pick: (() => void) | null, before: (() => void) | null)}
	{#each leg.hops
		.map((hop, index) => ({ hop, index }))
		.reverse() as { hop, index }, position (hop.id)}
		<span class="way-step">
			{@render gap(leg, position, before)}
			{@render chip(leg, hop, index)}
		</span>
	{/each}
	<span class="way-step">
		{@render gap(leg, leg.hops.length, before)}
		{@render ending(leg, pick)}
	</span>
{/snippet}

<!-- Where a line ends: refused, or at the target, straight from this machine when it is said so or no hop came before. -->
{#snippet outcome(way: string, through: boolean, address: string)}
	{#if way === REJECT}
		<IconBan class="size-3.5 shrink-0" aria-hidden="true" />
		{t('routing.short.reject')}
	{:else if way.startsWith('action:') && way !== DIRECT}
		<!-- An action this interface does not know yet: named as the server names it. -->
		{tOr('routing.short.' + actionOf(way), actionOf(way))}
	{:else}
		{#if way === DIRECT || !through}
			<span data-way-direct>{t('routing.short.direct')}</span>
			{@render arrow()}
		{/if}
		<IconGlobe class="size-3.5 shrink-0 text-fg-muted" aria-hidden="true" />
		{t('target')}
		{#if address}
			<span class="font-mono text-[12px]">{address}</span>
		{/if}
	{/if}
{/snippet}

<!-- What comes after the hops of a way: the fork its routes make, or where its connections end. A branch is picked by its end too, to say how it goes on. -->
{#snippet ending(leg: Leg, pick: (() => void) | null)}
	{#if leg.routes.length}
		<span class="way-end text-fg-muted" data-way-end="fork">
			<IconSplit class="size-3.5 shrink-0" aria-hidden="true" />
			{t('routing.title')}
		</span>
		{#if !leg.owner}
			<HelpTip concept={t('routing.title')} text={t('routing.hint')} />
		{/if}
	{:else}
		{@render end(HERE, leg.preceded || leg.hops.length > 0, leg.owner ? '' : target, pick)}
	{/if}
{/snippet}

{#snippet end(way: string, through: boolean, address: string, pick: (() => void) | null)}
	{#if pick}
		<button
			type="button"
			class="way-end hover:bg-surface-2"
			data-way-end={endOf(way)}
			onclick={pick}
		>
			{@render outcome(way, through, address)}
		</button>
	{:else}
		<span class="way-end" data-way-end={endOf(way)}>
			{@render outcome(way, through, address)}
		</span>
	{/if}
{/snippet}

<!-- How a branch goes on after what picks it: through its own way, or straight to where it ends. -->
{#snippet onward(
	leg: Leg,
	index: number,
	through: boolean,
	pick: () => void,
	before: (() => void) | null
)}
	{@const route = leg.routes[index]}
	{#if route.target === WAY}
		{@render chain(legOf(leg, index), pick, before)}
	{:else}
		<span class="way-step">
			{@render arrow()}
			{@render end(route.target, through, '', pick)}
		</span>
	{/if}
{/snippet}

<!-- The rows of the fork of a leg, in the order connections are tried against them: a line a route, and the connections none of them matches last. Where those go on through hops that fork again, their hops are a row, and the rows of that fork follow on the same level: what matches nothing reads down to one last row. -->
{#snippet rowsOf(leg: Leg)}
	{@const rest = restOf(leg.routes)}
	{@const matching = rest ? leg.routes.slice(0, -1) : leg.routes}
	{@const through = leg.preceded || leg.hops.length > 0}
	{@const last = leg.routes.length - 1}
	{@const pickRest = () => onpick({ kind: 'rest', owner: restKey(leg) })}
	{@const pickRestTarget = () => onpick({ kind: 'rest', owner: restKey(leg) }, 'target')}
	{@const addRoute = () => onfork(leg, leg.hops.length)}
	{#each matching as route, index (route.id)}
		{@const number = routeNumber(leg, index)}
		<li data-route={number} data-fork={leg.number}>
			<div class="way-line">
				<button
					type="button"
					id="map-route-{route.id}"
					class="way-node"
					aria-current={isRoute(route) ? 'true' : undefined}
					data-route-head
					data-invalid={routeInvalid(route, errors) ? '' : undefined}
					onclick={() => onpick({ kind: 'route', id: route.id })}
				>
					<span class="sr-only">{t('routing.routeTitle', { number })}</span>
					<span class="font-mono text-fg-subtle" aria-hidden="true">{number}</span>
					<!-- Each ends in a blank, which shows nowhere and keeps them apart where they are read out. -->
					{#each route.conditions as condition (condition.id)}
						<span class="min-w-0 [overflow-wrap:anywhere] text-fg-muted">
							{tOr('routing.kind.' + condition.kind, condition.kind)}
							<span class="font-mono text-fg">{valuesOf(condition.value) || '…'}</span>{' '}
						</span>
					{:else}
						<span>{t('routing.allConnections')}</span>
					{/each}
					{#if routeInvalid(route, errors)}
						<span class="sr-only">{t('routing.needsFixing')}</span>
					{/if}
				</button>
				{@render onward(
					leg,
					index,
					through,
					() => onpick({ kind: 'route', id: route.id }, 'target'),
					null
				)}
			</div>
			{#if route.target === WAY && route.routes.length}
				{@render branches(legOf(leg, index), 'ml-2')}
			{/if}
		</li>
	{/each}
	<li data-route-add data-fork={leg.number}>
		<button type="button" id={addId(leg)} class="btn btn-ghost h-7 px-2 text-xs" onclick={addRoute}>
			<IconPlus class="size-3.5" aria-hidden="true" />
			{t('routing.add')}
		</button>
	</li>
	{#if rest && rest.target === WAY && rest.routes.length}
		{@const onto = legOf(leg, last)}
		<!-- The connections no route matches go on: through these hops, to the fork whose rows come next. -->
		<li data-route-rest={onto.number} data-route-through data-fork={leg.number}>
			<div class="way-line">
				<button
					type="button"
					id="{ownerKey(leg)}-map-rest"
					class="way-node border-dashed"
					aria-current={isRest(leg) ? 'true' : undefined}
					data-rest-head
					onclick={pickRest}
				>
					<span class="sr-only">{t('routing.others')}</span>
					<span class="font-mono text-fg-subtle">{onto.number}</span>
					<span>{t(onto.hops.length ? 'routing.goesOn' : 'routing.goesOnFork')}</span>
				</button>
				{@render chain(onto, pickRestTarget, addRoute)}
			</div>
		</li>
		{@render rowsOf(onto)}
	{:else}
		<!-- The branch of the connections no route matches: always the last, and a route only once it does not just leave. -->
		<li data-route-rest={rest ? routeNumber(leg, last) : ''} data-fork={leg.number}>
			<div class="way-line">
				<button
					type="button"
					id="{ownerKey(leg)}-map-rest"
					class="way-node border-dashed"
					aria-current={isRest(leg) ? 'true' : undefined}
					data-rest-head
					onclick={pickRest}
				>
					{#if rest}
						<span class="font-mono text-fg-subtle">{routeNumber(leg, last)}</span>
					{/if}
					<span>{t('routing.others')}</span>
				</button>
				{#if rest}
					{@render onward(leg, last, through, pickRestTarget, addRoute)}
				{:else}
					<span class="way-step">
						{@render arrow()}
						{@render end(HERE, through, '', pickRestTarget)}
					</span>
				{/if}
			</div>
		</li>
	{/if}
{/snippet}

<!-- The routes that fork a leg, under what they fork. -->
{#snippet branches(leg: Leg, indent: string)}
	<ol class="branches way-branches {indent}" data-routes={leg.number}>
		{@render rowsOf(leg)}
	</ol>
{/snippet}

<div role="group" aria-label={t('routing.map')} data-way-map>
	<div class="way-line" data-way-line>
		<span class="inline-flex items-center gap-1.5 text-sm whitespace-nowrap text-fg">
			<span
				class="flex size-6 shrink-0 items-center justify-center rounded-full border border-accent bg-surface text-accent"
				aria-hidden="true"
			>
				<IconLaptop class="size-3.5" />
			</span>
			{t('thisMachine')}
		</span>
		{@render chain(trunk, null, null)}
	</div>
	{#if trunk.routes.length}
		{@render branches(trunk, 'ml-3')}
	{/if}
</div>
