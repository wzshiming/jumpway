<script lang="ts">
	import { tick, untrack } from 'svelte';
	import IconArrowDown from '~icons/lucide/arrow-down';
	import IconArrowLeft from '~icons/lucide/arrow-left';
	import IconArrowRight from '~icons/lucide/arrow-right';
	import IconArrowUp from '~icons/lucide/arrow-up';
	import IconPlus from '~icons/lucide/plus';
	import IconSplit from '~icons/lucide/split';
	import IconTrash from '~icons/lucide/trash-2';
	import { busy } from '../../lib/busy.svelte';
	import HopCard from '../../lib/components/rules/HopCard.svelte';
	import RouteConditions from '../../lib/components/rules/RouteConditions.svelte';
	import RouteTarget from '../../lib/components/rules/RouteTarget.svelte';
	import WayMap from '../../lib/components/rules/WayMap.svelte';
	import BandTitle from '../../lib/components/ui/BandTitle.svelte';
	import Button from '../../lib/components/ui/Button.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import IconButton from '../../lib/components/ui/IconButton.svelte';
	import { schemeOf } from '../../lib/format';
	import { t } from '../../lib/i18n.svelte';
	import { settingsRoute } from '../../lib/routes';
	import { BRANCH_ROLES, EXIT_ROLES, hopHost, hopTitle } from '../../lib/rule';
	import { newHop, type DraftErrors, type HopDraft } from '../../lib/ruleEditor';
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
		restOf,
		routeKinds,
		settleFork,
		WAY,
		type Found,
		type Leg,
		type Picked,
		type RouteDraft
	} from '../../lib/ruleRoutes';
	import type { Routing } from '../../lib/types';

	// The proxies connections pass on their way out, from this machine on; none connects directly.
	// The way of a proxy rule is a tree: after its hops, and where any of them begins, it can fork,
	// and its routes send some connections on another way, by their domain, their destination and
	// more, through hops of their own, which can fork again. The tree is drawn as one, a line a way,
	// and what is picked on it, one hop, one route or the rest of a fork, is edited beside it:
	// however deep the tree, no form is inside another. The DNS, if any, resolves the domains the
	// connections go to before they leave, whatever way of the tree they take.
	interface Props {
		way: HopDraft[];
		routes: RouteDraft[];
		// The DNS the rule resolves by; '' for none.
		dns: string;
		errors: DraftErrors;
		// The names of the DNS to choose from; null while unknown.
		dnsChoices: readonly string[] | null;
		// A proxy rule forks its way; a forward has one target and one way to it.
		forks: boolean;
		// The target of a forward, shown where its way ends.
		target: string;
		// What routes can be made of, as the server has it; null while unknown.
		routing: Routing | null;
		// The names of the lists of the configuration.
		lists: readonly string[];
		build: (current: string) => Promise<string | null>;
	}

	let {
		way = $bindable(),
		routes = $bindable(),
		dns = $bindable(),
		errors = $bindable(),
		dnsChoices,
		forks,
		target,
		routing,
		lists,
		build
	}: Props = $props();

	// A DNS the rule names that the config no longer has stays selectable, so it is not silently dropped.
	const choices = $derived.by(() => {
		const known = dnsChoices ?? [];
		return dns && !known.includes(dns) ? [dns, ...known] : known;
	});

	const NONE: RouteDraft[] = [];
	const kinds = $derived(routeKinds(routing));
	// What a forward keeps of the routes it had as a proxy shows nowhere.
	const legs = $derived(legsOf(way, forks ? routes : NONE));

	// What is being edited. Until something is picked, and once what was picked is gone, that is
	// where the way begins: the hop this machine dials, or without hops the first branch of its fork.
	let picked = $state<Picked | null>(null);
	const first = $derived.by((): Picked | null => {
		const [trunk] = legs;
		const hop = trunk.hops[trunk.hops.length - 1];
		if (hop) return { kind: 'hop', id: hop.id };
		return trunk.routes.length ? { kind: 'route', id: trunk.routes[0].id } : null;
	});
	const found = $derived(findPicked(legs, picked) ?? findPicked(legs, first));

	let panel = $state<HTMLElement | null>(null);

	const prefixOf = (leg: Leg) => (leg.owner ? `route-${leg.owner.id}` : 'exit');
	const rolesOf = (leg: Leg) => (leg.preceded ? BRANCH_ROLES : EXIT_ROLES);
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

	// Without the hop, the one before it is edited, or the one after; without any, what its way is of.
	function removeHop(at: Found & { kind: 'hop' }) {
		const { leg, index } = at;
		leg.hops.splice(index, 1);
		const near = leg.hops[index] ?? leg.hops[index - 1];
		void pick(
			near ? { kind: 'hop', id: near.id } : leg.owner ? { kind: 'route', id: leg.owner.id } : null
		);
	}

	// Moves a hop one place earlier (-1) or later (1) as connections pass its way, which is written
	// from its far end.
	function moveHop(at: Found & { kind: 'hop' }, offset: -1 | 1) {
		const { leg, index, hop } = at;
		const to = index - offset;
		[leg.hops[index], leg.hops[to]] = [leg.hops[to], leg.hops[index]];
		const again = offset < 0 ? to < leg.hops.length - 1 : to > 0;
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
			const invalid = firstInvalid(way, forks ? routes : NONE, marked);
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
						<span class="tag shrink-0 text-fg-muted">{schemeOf(urls[0]) || '?'}</span>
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

<fieldset
	class="band"
	disabled={busy.value}
	aria-labelledby="exit-heading"
	aria-describedby="exit-heading-help"
>
	<BandTitle
		id="exit-heading"
		title={t('exitChain')}
		help={t('exitChainHint') + ' ' + t(forks ? 'routing.mapHelp' : 'routing.mapHelpPlain')}
	/>
	<div class="@container">
		<!-- Beside each other where there is room; where there is not, what is edited comes under the map. -->
		<div class="flex flex-col gap-4 @3xl:flex-row @3xl:items-start">
			<div class="min-w-0 flex-1">
				<WayMap
					hops={way}
					{routes}
					{errors}
					{forks}
					{target}
					{found}
					onpick={(next, part) => void pick(next, part)}
					onaddhop={addHop}
					onfork={fork}
				/>
				<p class="mt-3 text-xs text-fg-muted" data-map-hint>
					{t(forks ? 'routing.mapHint' : 'routing.mapHintPlain')}
				</p>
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
					{@const position = at.leg.hops.length - 1 - at.index}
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
										<IconArrowLeft class="size-4" aria-hidden="true" />
									</IconButton>
									<IconButton
										id="{hopId}-later"
										label={t('routing.moveLater')}
										disabled={position === at.leg.hops.length - 1}
										onclick={() => moveHop(at, 1)}
									>
										<IconArrowRight class="size-4" aria-hidden="true" />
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
							<RouteConditions
								bind:route={() => at.route, () => {}}
								bind:errors
								{routing}
								{lists}
							/>
							<div class="mt-3">
								<RouteTarget
									{id}
									target={at.route.target}
									hints="routing.target."
									{routing}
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
							onchoose={(next) => setRest(at, next)}
						/>
						{#if at.route && at.route.target === WAY}
							{@render hopsOf(legOf(at.leg, at.leg.routes.length - 1), id)}
						{/if}
					</div>
				{:else}
					<!-- Nothing on the way yet: what it can begin with. -->
					<p class="text-sm text-fg">{t('routing.emptyChain')}</p>
					<div class="mt-3 flex flex-wrap items-center gap-2">
						<Button id="exit-add-hop" variant="secondary" onclick={() => addHop(legs[0], 0)}>
							<IconPlus class="size-4" aria-hidden="true" />
							{t('addHop')}
						</Button>
						{#if forks}
							<Button id="exit-fork" variant="ghost" onclick={() => fork(legs[0], 0)}>
								<IconSplit class="size-4" aria-hidden="true" />
								{t('routing.splitLocal')}
							</Button>
						{/if}
					</div>
				{/if}
			</section>
		</div>
	</div>
	<div class="mt-4 max-w-sm">
		<Field id="exit-dns" label={t('ruleDNS')} help={t('ruleDNSHelp')}>
			{#snippet children({ describedBy })}
				<select id="exit-dns" class="input" bind:value={dns} aria-describedby={describedBy}>
					<option value="">{t('ruleDNSNone')}</option>
					{#each choices as name (name)}
						<option value={name}>{name}</option>
					{/each}
				</select>
			{/snippet}
		</Field>
		{#if dnsChoices !== null && dnsChoices.length === 0}
			<p class="mt-1 text-xs text-fg-muted" data-dns-empty>
				<a href={settingsRoute('dns')} class="text-link hover:underline">{t('ruleDNSAdd')}</a>
			</p>
		{/if}
	</div>
</fieldset>
