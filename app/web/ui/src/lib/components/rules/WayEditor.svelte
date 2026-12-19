<script lang="ts">
	import { tick, untrack } from 'svelte';
	import IconArrowDown from '~icons/lucide/arrow-down';
	import IconArrowUp from '~icons/lucide/arrow-up';
	import IconPlus from '~icons/lucide/plus';
	import IconSplit from '~icons/lucide/split';
	import IconTrash from '~icons/lucide/trash-2';
	import { schemeOf } from '../../format';
	import { nodeIndex } from '../../nodeIndex.svelte';
	import { isGroup, isNodeName } from '../../nodes';
	import { list } from '../../list';
	import { t } from '../../i18n.svelte';
	import { BRANCH_ROLES, EXIT_ROLES, hopHost, hopTitle, LISTEN_ROLES } from '../../rule';
	import { newHop, type DraftErrors, type HopDraft } from '../../ruleEditor';
	import {
		addHopAt,
		findPicked,
		firstInvalid,
		forkAt,
		HERE,
		hopInvalid,
		legOf,
		legsOf,
		newRest,
		newRoute,
		restOf,
		routeKinds,
		settleFork,
		WAY,
		type Found,
		type Leg,
		type Picked,
		type RouteDraft
	} from '../../ruleRoutes';
	import type { Routing } from '../../types';
	import Button from '../ui/Button.svelte';
	import IconButton from '../ui/IconButton.svelte';
	import HopCard from './HopCard.svelte';
	import RouteTest from './RouteTest.svelte';
	import RouteConditions from './RouteConditions.svelte';
	import RouteTarget from './RouteTarget.svelte';
	import WayMap from './WayMap.svelte';

	// The ways of a rule, edited on their map: the tree is drawn as one, from this machine on, and
	// what is picked on it, one hop, one route or the rest of a fork, is edited beside it: however
	// deep the tree, no form is inside another. The listen way opens the port at its far end; the
	// forward way of a proxy rule forks, after its hops and where any of them begins: its routes
	// send some connections on another way, by their domain, their destination and more, through
	// hops of their own, which can fork again.
	interface Props {
		way: HopDraft[];
		// The routes that fork the forward way.
		routes: RouteDraft[];
		// The hops of the listen way; null where it takes none.
		listen: HopDraft[] | null;
		errors: DraftErrors;
		// The address clients connect to.
		address: string;
		// The forward way takes no hop: its target is a virtual channel.
		sealed: boolean;
		// A proxy rule forks its forward way; a forward has one target and one way to it.
		forks: boolean;
		// The target of a forward, shown where its way ends.
		target: string;
		// What routes can be made of, as the server has it; null while unknown.
		routing: Routing | null;
		// The names of the lists of the configuration.
		lists: readonly string[];
		// The names of the proxy rules the routes can hand connections to.
		rules?: readonly string[];
		build: (current: string) => Promise<string | null>;
	}

	const NONE: RouteDraft[] = [];
	const NO_HOPS: HopDraft[] = [];

	let {
		way = $bindable(),
		routes = $bindable(),
		listen = $bindable(),
		errors = $bindable(),
		address,
		sealed,
		forks,
		target,
		routing,
		lists,
		rules = [],
		build
	}: Props = $props();

	const kinds = $derived(routeKinds(routing));
	// What the first entry of a hop is: its scheme, or a node or a group of them.
	function hopTag(entry: string): string {
		if (!isNodeName(entry)) return schemeOf(entry) || '?';
		const node = nodeIndex.known.get(entry);
		return t(node && isGroup(node) ? 'nodes.tag.group' : 'nodes.tag.node');
	}
	// What a forward keeps of the routes it had as a proxy shows nowhere.
	const forked = $derived(forks ? routes : NONE);
	// The routes the destination tested last takes, marked on the map.
	let traced: ReadonlySet<number> = $state(new Set());
	const tree = $derived(legsOf(sealed ? NO_HOPS : way, forked));
	const entry = $derived<Leg | null>(
		listen
			? { owner: null, number: '', hops: listen, routes: NONE, preceded: false, inward: true }
			: null
	);
	// The place of a hop as connections pass it: the forward way is written from its far end, and
	// so is the listen way, which connections come in by from there.
	const placeOf = (leg: Leg, index: number) => (leg.inward ? index : leg.hops.length - 1 - index);

	// What is being edited. Until something is picked, and once what was picked is gone, that is
	// where the forward way begins: the hop this machine dials, or without hops the first branch of
	// its fork.
	let picked = $state<Picked | null>(null);
	const first = $derived.by((): Picked | null => {
		const [trunk] = tree;
		const hop = trunk.hops[trunk.hops.length - 1];
		if (hop) return { kind: 'hop', id: hop.id };
		return trunk.routes.length ? { kind: 'route', id: trunk.routes[0].id } : null;
	});
	// A hop is of either way; a route or the rest of a fork only of the forward one.
	const find = (what: Picked | null): Found | null =>
		(what?.kind === 'hop' && entry ? findPicked([entry], what) : null) ?? findPicked(tree, what);
	const found = $derived(find(picked) ?? find(first));

	let panel = $state<HTMLElement | null>(null);

	const prefixOf = (leg: Leg) =>
		leg.owner ? `route-${leg.owner.id}` : leg.inward ? 'listen' : 'exit';
	const rolesOf = (leg: Leg) =>
		leg.inward ? LISTEN_ROLES : leg.preceded ? BRANCH_ROLES : EXIT_ROLES;
	// What names the controls of the rest of a fork while no route is it.
	const restId = (leg: Leg) => (leg.owner ? `route-${leg.owner.id}-rest` : 'routes-rest');
	// The hops of a way as connections pass them, each with its place in the way as written.
	const flowOf = (hops: readonly HopDraft[]) =>
		hops.map((hop, index) => ({ hop, index })).reverse();

	async function focus(id: string) {
		await tick();
		document.getElementById(id)?.focus();
	}

	// What is picked on the map is edited in the panel, so focus goes there: to how the branch goes
	// on when it was picked by its end, to the panel itself otherwise.
	async function pick(next: Picked | null, part?: 'target') {
		picked = next;
		await tick();
		const control =
			part === 'target'
				? panel?.querySelector<HTMLElement>('[data-route-target] input:checked')
				: null;
		(control ?? panel)?.focus();
	}

	function addHop(leg: Leg, gap: number) {
		const hop = addHopAt(leg.hops, gap);
		picked = { kind: 'hop', id: hop.id };
		void focus(`${prefixOf(leg)}-url-${hop.urls[0].id}`);
	}

	// A new route is there to fill in: what it matches first.
	function fork(leg: Leg, gap: number) {
		const route = forkAt(leg, gap, kinds, lists);
		picked = { kind: 'route', id: route.id };
		void focus(
			route.conditions.length
				? `route-condition-${route.conditions[0].id}-kind`
				: `route-${route.id}-target-${route.target}`
		);
	}

	// One more route of a fork, at its place among them, there to fill in.
	function addRoute(leg: Leg, index: number) {
		const route = newRoute(kinds, lists);
		leg.routes.splice(index, 0, route);
		picked = { kind: 'route', id: route.id };
		void focus(
			route.conditions.length
				? `route-condition-${route.conditions[0].id}-kind`
				: `route-${route.id}-target-${route.target}`
		);
	}

	// Without the hop, the one before it is edited, or the one after; without any, what its way is of.
	function removeHop(at: Found & { kind: 'hop' }) {
		const { leg, index } = at;
		leg.hops.splice(index, 1);
		const near = leg.hops[index] ?? leg.hops[index - 1];
		void pick(
			near ? { kind: 'hop', id: near.id } : leg.owner ? { kind: 'route', id: leg.owner.id } : null
		);
	}

	// Moves a hop one place earlier (-1) or later (1) as connections pass its way.
	function moveHop(at: Found & { kind: 'hop' }, offset: -1 | 1) {
		const { leg, index, hop } = at;
		const to = leg.inward ? index + offset : index - offset;
		[leg.hops[index], leg.hops[to]] = [leg.hops[to], leg.hops[index]];
		const place = placeOf(leg, to);
		const again = offset < 0 ? place > 0 : place < leg.hops.length - 1;
		void focus(`${prefixOf(leg)}-hop-${hop.id}-${offset < 0 === again ? 'earlier' : 'later'}`);
	}

	// With no route left to tell the rest from, the way does not fork there: the hops the rest went
	// on through are the way's own again, and what the fork was of is edited.
	function removeRoute(at: Found & { kind: 'route' }) {
		const { leg, index } = at;
		leg.routes.splice(index, 1);
		const near = leg.routes[index] ?? leg.routes[index - 1];
		if (settleFork(leg.hops, leg.routes) || !near)
			return void pick(leg.owner ? { kind: 'route', id: leg.owner.id } : null);
		void pick({ kind: 'route', id: near.id });
	}

	function moveRoute(at: Found & { kind: 'route' }, offset: -1 | 1) {
		const { leg, index, route } = at;
		const to = index + offset;
		[leg.routes[index], leg.routes[to]] = [leg.routes[to], leg.routes[index]];
		const count = leg.routes.length - (restOf(leg.routes) ? 1 : 0);
		const again = offset < 0 ? to > 0 : to < count - 1;
		void focus(`route-${route.id}-${offset < 0 === again ? 'up' : 'down'}`);
	}

	// Going on through more hops starts with one to fill in.
	function setTarget(route: RouteDraft, next: string) {
		route.target = next;
		if (next === WAY && !route.way.length && !route.routes.length) route.way.push(newHop());
	}

	// The rest leaves where the fork is until it is said to go on another way: then it is a route.
	function setRest(at: Found & { kind: 'rest' }, next: string) {
		if (at.route) setTarget(at.route, next);
		else if (next !== HERE) at.leg.routes.push(newRest(next));
	}

	// A save that does not read marks what is wrong, and what is marked is edited one at a time: the
	// first of it is picked, so that the field to put right is there to go to. Only a new set of
	// errors picks: those of a field are cleared as it is edited, which moves nothing.
	$effect(() => {
		const marked = errors;
		untrack(() => {
			const hop = [...(listen ?? [])].reverse().find((entry) => hopInvalid(entry, marked));
			const invalid = hop
				? { kind: 'hop' as const, id: hop.id }
				: firstInvalid(sealed ? NO_HOPS : way, forked, marked);
			if (invalid) picked = invalid;
		});
	});
</script>

<!-- The hops a branch goes on through, each to be picked, and one more to add after them. -->
{#snippet hopsOf(leg: Leg, id: string)}
	<div class="mt-3" data-panel-hops>
		<p class="field-label">{t('routing.way')}</p>
		<div class="flex flex-wrap items-center gap-1.5">
			{#each flowOf(leg.hops) as { hop, index } (hop.id)}
				{@const urls = hop.urls.map((url) => url.value.trim()).filter(Boolean)}
				<button
					type="button"
					class="way-node"
					data-invalid={hopInvalid(hop, errors) ? '' : undefined}
					onclick={() => void pick({ kind: 'hop', id: hop.id })}
				>
					<span class="sr-only">{hopTitle(index, leg.hops.length, rolesOf(leg))}</span>
					{#if urls.length}
						<span class="min-w-0 truncate font-mono text-[12px] text-fg">{hopHost(urls[0])}</span>
						<span class="tag shrink-0 text-fg-muted">{hopTag(urls[0])}</span>
					{:else}
						<span class="text-fg-subtle italic">{t('routing.blankHop')}</span>
					{/if}
				</button>
			{/each}
			<Button id="{id}-add-hop" variant="ghost" onclick={() => addHop(leg, leg.hops.length)}>
				<IconPlus class="size-4" aria-hidden="true" />
				{t('addHop')}
			</Button>
		</div>
		<p class="mt-1 text-xs text-fg-muted">{t('routing.wayPick')}</p>
	</div>
{/snippet}

<div class="@container">
	<!-- Beside each other where there is room; where there is not, what is edited comes under the map. -->
	<div class="flex flex-col gap-4 @3xl:flex-row @3xl:items-start">
		<div class="min-w-0 flex-1">
			<WayMap
				hops={sealed ? NO_HOPS : way}
				routes={forked}
				{listen}
				{errors}
				{forks}
				{target}
				{address}
				{sealed}
				{found}
				onpick={(next, part) => void pick(next, part)}
				onaddhop={addHop}
				onfork={fork}
				{traced}
				onaddroute={addRoute}
			/>
			<p class="mt-3 text-xs text-fg-muted" data-map-hint>
				{t(forks ? 'routing.mapHint' : 'routing.mapHintPlain')}
			</p>
			{#if forked.length}
				<RouteTest
					way={sealed ? NO_HOPS : way}
					routes={forked}
					protocols={list(kinds.find((kind) => kind.name === 'protocol')?.values)}
					bind:traced
				/>
			{/if}
		</div>
		<section
			bind:this={panel}
			id="exit-panel"
			class="scroll-mb-24 rounded-lg border border-line bg-surface p-3 outline-none @3xl:sticky @3xl:top-4 @3xl:w-[26rem] @3xl:shrink-0"
			tabindex="-1"
			aria-label={t('routing.editing')}
			data-panel={found?.kind ?? 'none'}
		>
			{#if found?.kind === 'hop'}
				{@const at = found}
				{@const prefix = prefixOf(at.leg)}
				{@const hopId = `${prefix}-hop-${at.hop.id}`}
				{@const position = placeOf(at.leg, at.index)}
				{#key at.hop.id}
					<div id={hopId} aria-labelledby="{hopId}-title" data-panel-hop>
						<HopCard
							bind:hop={() => at.hop, () => {}}
							bind:errors
							idPrefix={prefix}
							title={hopTitle(at.index, at.leg.hops.length, rolesOf(at.leg))}
							note={at.leg.owner
								? at.leg.owner.conditions.length
									? t('routing.hopOfRoute', { number: at.leg.number })
									: t('routing.hopOfRest')
								: ''}
							{build}
						>
							{#snippet actions()}
								<IconButton
									id="{hopId}-earlier"
									label={t('routing.moveEarlier')}
									disabled={position === 0}
									onclick={() => moveHop(at, -1)}
								>
									<IconArrowUp class="size-4" aria-hidden="true" />
								</IconButton>
								<IconButton
									id="{hopId}-later"
									label={t('routing.moveLater')}
									disabled={position === at.leg.hops.length - 1}
									onclick={() => moveHop(at, 1)}
								>
									<IconArrowDown class="size-4" aria-hidden="true" />
								</IconButton>
								<IconButton label={t('deleteHop')} onclick={() => removeHop(at)}>
									<IconTrash class="size-4" aria-hidden="true" />
								</IconButton>
							{/snippet}
						</HopCard>
					</div>
				{/key}
			{:else if found?.kind === 'route'}
				{@const at = found}
				{@const id = `route-${at.route.id}`}
				{@const count = at.leg.routes.length - (restOf(at.leg.routes) ? 1 : 0)}
				{#key at.route.id}
					<div {id} aria-labelledby="{id}-title" data-panel-route={at.number}>
						<div class="mb-2 flex flex-wrap items-center justify-between gap-2">
							<h4 id="{id}-title" class="text-sm font-medium">
								{t('routing.routeTitle', { number: at.number })}
							</h4>
							<div class="flex items-center gap-0.5">
								<IconButton
									id="{id}-up"
									label={t('up')}
									disabled={at.index === 0}
									onclick={() => moveRoute(at, -1)}
								>
									<IconArrowUp class="size-4" aria-hidden="true" />
								</IconButton>
								<IconButton
									id="{id}-down"
									label={t('down')}
									disabled={at.index === count - 1}
									onclick={() => moveRoute(at, 1)}
								>
									<IconArrowDown class="size-4" aria-hidden="true" />
								</IconButton>
								<IconButton label={t('routing.delete')} onclick={() => removeRoute(at)}>
									<IconTrash class="size-4" aria-hidden="true" />
								</IconButton>
							</div>
						</div>
						<RouteConditions bind:route={() => at.route, () => {}} bind:errors {routing} {lists} />
						<div class="mt-3">
							<RouteTarget
								{id}
								target={at.route.target}
								hints="routing.target."
								{routing}
								{rules}
								onchoose={(next) => setTarget(at.route, next)}
							/>
						</div>
						{#if at.route.target === WAY}
							{@render hopsOf(legOf(at.leg, at.index), id)}
						{/if}
					</div>
				{/key}
			{:else if found?.kind === 'rest'}
				{@const at = found}
				{@const id = at.route ? `route-${at.route.id}` : restId(at.leg)}
				<div aria-labelledby="{restId(at.leg)}-title" data-panel-rest={at.number}>
					<h4 id="{restId(at.leg)}-title" class="text-sm font-medium">{t('routing.others')}</h4>
					<p class="mt-0.5 mb-3 text-xs text-fg-muted">{t('routing.othersHint')}</p>
					<RouteTarget
						{id}
						target={at.route ? at.route.target : HERE}
						hints="routing.rest."
						{routing}
						{rules}
						onchoose={(next) => setRest(at, next)}
					/>
					{#if at.route && at.route.target === WAY}
						{@render hopsOf(legOf(at.leg, at.leg.routes.length - 1), id)}
					{/if}
				</div>
			{:else}
				<!-- Nothing on the way yet: what it can begin with. -->
				<p class="text-sm text-fg">{t(sealed ? 'routing.emptySealed' : 'routing.emptyChain')}</p>
				{#if !sealed}
					<div class="mt-3 flex flex-wrap items-center gap-2">
						<Button id="exit-add-hop" variant="secondary" onclick={() => addHop(tree[0], 0)}>
							<IconPlus class="size-4" aria-hidden="true" />
							{t('addHop')}
						</Button>
						{#if forks}
							<Button id="exit-fork" variant="ghost" onclick={() => fork(tree[0], 0)}>
								<IconSplit class="size-4" aria-hidden="true" />
								{t('routing.splitLocal')}
							</Button>
						{/if}
					</div>
				{/if}
			{/if}
		</section>
	</div>
</div>
