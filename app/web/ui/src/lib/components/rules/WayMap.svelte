<script lang="ts">
	import type { Snippet } from 'svelte';
	import IconArrowRight from '~icons/lucide/arrow-right';
	import IconBan from '~icons/lucide/ban';
	import IconCable from '~icons/lucide/cable';
	import IconForward from '~icons/lucide/forward';
	import IconGlobe from '~icons/lucide/globe';
	import IconLaptop from '~icons/lucide/laptop';
	import IconPlus from '~icons/lucide/plus';
	import IconSplit from '~icons/lucide/split';
	import IconUsers from '~icons/lucide/users';
	import { tooltip } from '../../actions/tooltip.svelte';
	import { GEO_TYPING_DELAY_MS } from '../../geo.svelte';
	import { t, tOr } from '../../i18n.svelte';
	import { BRANCH_ROLES, EXIT_ROLES, hopTitle, LISTEN_ROLES } from '../../rule';
	import type { DraftErrors, HopDraft } from '../../ruleEditor';
	import {
		actionTarget,
		HERE,
		hopInvalid,
		legOf,
		restOf,
		routeInvalid,
		routeNumber,
		ruleOf,
		conditionPieces,
		WAY,
		type Found,
		type Leg,
		type Picked,
		type RouteDraft
	} from '../../ruleRoutes';
	import Address from '../inspect/Address.svelte';
	import HopRef from '../inspect/HopRef.svelte';
	import HelpTip from '../ui/HelpTip.svelte';

	// The ways of a rule as the tree they are, and what they are edited on, read down as a
	// connection travels, every place a row of its own. Above this machine is the listen way, from
	// the clients, where the port is opened, through its hops; below it the forward way, through
	// the hops of the rule to where its connections end, and under each forward way that forks a
	// row a route, with what it matches, then the hops it goes on through and where it ends. Every
	// hop, every route and the branch of the connections no route matches is picked here, to be
	// edited beside the map, one at a time; nothing is edited in it. A plus before a row adds
	// there: a hop, or a fork. The rows of a fork are in the order connections are tried against
	// them: where the connections no route matches go on through hops and fork again, those hops
	// are a row, and the routes after them are under it, a level in.
	// A map that is `readonly` is the same drawing with nothing to pick or add: what a rule shows
	// of its ways where it is not edited.
	const NO_ROUTES: ReadonlySet<number> = new Set();

	interface Props {
		hops: HopDraft[];
		routes?: RouteDraft[];
		// Marks what does not read: errors.urls by UrlDraft.id, errors.routeValues by ConditionDraft.id.
		errors?: DraftErrors;
		// A proxy rule forks its way; a forward has one target and one way to it.
		forks?: boolean;
		// The target of a forward, shown where its way ends.
		target?: string;
		// The hops of the listen way, written as the forward way is, from its far end: the first binds
		// the port, the last is dialed by this machine. Null where it takes none: a virtual channel.
		listen?: HopDraft[] | null;
		// The address clients connect to, said beside them.
		address?: string;
		// The forward way takes no hop: its target is a virtual channel.
		sealed?: boolean;
		// Nothing is picked or added: a hop opens its card.
		readonly?: boolean;
		// What is being edited.
		found?: Found | null;
		// Picks a hop, a route or the rest of a fork; `target` when it is how it goes on that is asked for.
		onpick?: (picked: Picked, part?: 'target') => void;
		// Adds a hop to a leg after `gap` of its hops, as connections pass them.
		onaddhop?: (leg: Leg, gap: number) => void;
		// Forks a leg there.
		onfork?: (leg: Leg, gap: number) => void;
		// Adds a route to the fork of a leg, at its place among them.
		onaddroute?: (leg: Leg, index: number) => void;
		// The routes a tested destination takes, by RouteDraft.id: their rows are marked.
		traced?: ReadonlySet<number>;
	}

	const NONE: RouteDraft[] = [];
	const UNMARKED: DraftErrors = {};
	const nothing = () => {};

	let {
		hops,
		routes = NONE,
		errors = UNMARKED,
		forks = false,
		target = '',
		listen = null,
		address = '',
		sealed = false,
		readonly = false,
		found = null,
		onpick = nothing,
		onaddhop = nothing,
		onfork = nothing,
		onaddroute = nothing,
		traced = NO_ROUTES
	}: Props = $props();

	const DIRECT = actionTarget('direct');
	const REJECT = actionTarget('reject');
	const VIRTUAL = 'virtual://';
	const NO_HOPS: HopDraft[] = [];

	const trunk = $derived<Leg>({
		owner: null,
		number: '',
		hops,
		routes: forks ? routes : NONE,
		preceded: false
	});
	const entry = $derived<Leg>({
		owner: null,
		number: '',
		hops: listen ?? NO_HOPS,
		routes: NONE,
		preceded: false,
		inward: true
	});
	// A way that takes no hop has no place to add one at.
	const closed = (leg: Leg) => (leg.inward ? listen === null : !leg.owner && sealed);
	// The hops of a way as this machine reaches them, each with its place in the way as written:
	// from its far end.
	const flowOf = (leg: Leg) => leg.hops.map((hop, index) => ({ hop, index })).reverse();
	const rolesOf = (leg: Leg) =>
		leg.inward ? LISTEN_ROLES : leg.preceded ? BRANCH_ROLES : EXIT_ROLES;

	const ownerKey = (leg: Leg) =>
		leg.owner ? `route-${leg.owner.id}` : leg.inward ? 'listen' : 'exit';
	const gapId = (leg: Leg, gap: number) => `${ownerKey(leg)}-gap-${gap}`;
	const addId = (leg: Leg) => (leg.owner ? `route-${leg.owner.id}-add-route` : 'routes-add');
	const restKey = (leg: Leg) => leg.owner?.id ?? null;

	const isHop = (hop: HopDraft) => found?.kind === 'hop' && found.hop.id === hop.id;
	const isRoute = (route: RouteDraft) => found?.kind === 'route' && found.route.id === route.id;
	const isRest = (leg: Leg) => found?.kind === 'rest' && restKey(found.leg) === restKey(leg);

	// What a plus adds after: the hop before it, or what its way begins at.
	const gapLabel = (leg: Leg, gap: number) =>
		leg.inward
			? gap < leg.hops.length
				? t('routing.addAfterListenHop', { number: leg.hops.length - gap })
				: t('routing.addAfterClients')
			: gap > 0
				? t('routing.addAfterHop', { number: leg.hops.length - gap + 1 })
				: !leg.owner
					? t('routing.addAfterLocal')
					: leg.owner.conditions.length
						? t('routing.addAtStart', { number: leg.number })
						: t('routing.addAtRestStart');

	// What the fork beside a plus forks after.
	const forkLabelOf = (leg: Leg, gap: number) =>
		gap > 0
			? t('routing.forkAfterHop', { number: leg.hops.length - gap + 1 })
			: !leg.owner
				? t('routing.forkAfterLocal')
				: t('routing.forkAtStart', { number: leg.number });

	// As many values of a condition as read at a glance; the others are counted.
	const SHOWN_VALUES = 4;
	const valuesOf = (values: readonly string[]): string => {
		return (
			values.slice(0, SHOWN_VALUES).join(', ') +
			(values.length > SHOWN_VALUES
				? ' ' + t('routing.moreValues', { count: values.length - SHOWN_VALUES })
				: '')
		);
	};
	const actionOf = (way: string) => way.replace(/^action:/, '');
	// Where a line ends: at the target, or by the action that takes its connections.
	const endOf = (way: string) =>
		way.startsWith('action:') ? actionOf(way) : ruleOf(way) !== null ? 'rule' : 'target';
</script>

{#snippet arrow()}
	<IconArrowRight class="size-3.5 shrink-0 text-fg-subtle" aria-hidden="true" />
{/snippet}

<!-- A place on a line: after this machine, after a hop, or where the way of a route begins. Where
     the way of the rest of a fork begins, a fork is one more route of that fork: before adds it. -->
{#snippet gap(leg: Leg, position: number, before: (() => void) | null)}
	{@const id = gapId(leg, position)}
	{@const label = gapLabel(leg, position)}
	<!-- A fork there. Where the way forks already it is one more route of that fork, tried first; where the way of the rest of a fork begins, one more route of the fork before. -->
	{@const forkable = forks && !leg.inward}
	{@const joins = position === 0 && before ? before : null}
	{@const forked = position === leg.hops.length && leg.routes.length > 0}
	{#if !readonly && !closed(leg)}
		<span class="way-step way-plus" data-gap={position}>
			<button
				type="button"
				{id}
				class="way-gap"
				aria-label={label}
				data-gap-hop
				onclick={() => onaddhop(leg, position)}
				use:tooltip={label}
			>
				<IconPlus class="size-3" aria-hidden="true" />
			</button>
			{#if forkable}
				{@const forkLabel = joins ? t('routing.addBeforeRest') : forkLabelOf(leg, position)}
				<button
					type="button"
					id="{id}-fork"
					class="way-gap"
					aria-label={forkLabel}
					data-gap-fork
					onclick={() => (joins ? joins() : forked ? onaddroute(leg, 0) : onfork(leg, position))}
					use:tooltip={forkLabel}
				>
					<IconSplit class="size-3" aria-hidden="true" />
				</button>
			{/if}
			{#if forked && !leg.owner}
				<HelpTip concept={t('routing.title')} text={t('routing.hint')} />
			{/if}
		</span>
	{/if}
{/snippet}

<!-- A hop: the host of its first server, the protocol, and how many more servers balance it. -->
{#snippet chip(leg: Leg, hop: HopDraft, index: number)}
	{@const urls = hop.urls.map((url) => url.value.trim()).filter(Boolean)}
	{@const title = hopTitle(index, leg.hops.length, rolesOf(leg))}
	{@const invalid = hopInvalid(hop, errors)}
	{#if readonly}
		<span class="way-node way-still" data-hop={index + 1}>
			<HopRef {title} {urls} />
		</span>
	{:else}
		<!-- The button that picks the hop lies under what is drawn of it; the tags of its address and protocol stay pressable on top. -->
		<span
			class="way-node relative"
			aria-current={isHop(hop) ? 'true' : undefined}
			data-hop={index + 1}
			data-invalid={invalid ? '' : undefined}
		>
			<button
				type="button"
				id="map-hop-{hop.id}"
				class="absolute inset-0 cursor-pointer rounded-md"
				aria-current={isHop(hop) ? 'true' : undefined}
				data-hop-pick
				onclick={() => onpick({ kind: 'hop', id: hop.id })}
				use:tooltip={title}
			>
				<span class="sr-only">
					{title}{#if invalid}{' '}{t('routing.needsFixing')}{/if}
				</span>
			</button>
			<span
				class="pointer-events-none relative flex max-w-full min-w-0 [&_button]:pointer-events-auto"
			>
				{#if urls.length}
					<HopRef {title} {urls} delay={GEO_TYPING_DELAY_MS} />
				{:else}
					<span class="text-fg-subtle italic">{t('routing.blankHop')}</span>
				{/if}
			</span>
		</span>
	{/if}
{/snippet}

<!-- The hops of a way, as connections pass them, each behind a place to add at, and what comes after them behind the last. A line breaks before such a place, never between an arrow and what it points at. -->
{#snippet chain(leg: Leg, pick: (() => void) | null, before: (() => void) | null)}
	{#each flowOf(leg) as { hop, index }, position (hop.id)}
		{@render gap(leg, position, before)}
		<span class="way-step">
			{@render chip(leg, hop, index)}
		</span>
	{/each}
	{@render gap(leg, leg.hops.length, before)}
	<!-- Where the way forks, its routes hang under the line: nothing more is on it. -->
	{#if !leg.routes.length}
		<span class="way-step">
			{@render ending(leg, pick)}
		</span>
	{/if}
{/snippet}

<!-- Where a line ends: refused, handed to a rule, or at the target, straight from this machine when it skips the hops before. -->
{#snippet outcome(way: string, through: boolean, address: string)}
	{#if way === REJECT}
		<IconBan class="size-3.5 shrink-0" aria-hidden="true" />
		{t('routing.short.reject')}
	{:else if ruleOf(way) !== null}
		<!-- On as another rule forwards its own connections, from this machine. -->
		<IconForward class="size-3.5 shrink-0 text-fg-muted" aria-hidden="true" />
		{t('routing.toRule', { rule: ruleOf(way) ?? '' })}
	{:else if way.startsWith('action:') && way !== DIRECT}
		<!-- An action this interface does not know yet: named as the server names it. -->
		{tOr('routing.short.' + actionOf(way), actionOf(way))}
	{:else if address.startsWith(VIRTUAL)}
		<!-- Into a channel between rules: nothing leaves this machine there. -->
		<IconCable class="size-3.5 shrink-0 text-fg-muted" aria-hidden="true" />
		{t('target')}
		{@render place(address)}
	{:else}
		<!-- Said only where it skips the hops before: with none, every line leaves this machine directly. -->
		{#if way === DIRECT && through}
			<span data-way-direct>{t('routing.short.direct')}</span>
			{@render arrow()}
		{/if}
		<IconGlobe class="size-3.5 shrink-0 text-fg-muted" aria-hidden="true" />
		{t('target')}
		{#if address}
			{@render place(address)}
		{/if}
	{/if}
{/snippet}

<!-- An address beside what it is of. Where the map is only read it is what the rule runs with, and says where it is. -->
{#snippet place(address: string)}
	<Address
		{address}
		class="text-[12px] [overflow-wrap:anywhere]"
		delay={readonly ? 0 : GEO_TYPING_DELAY_MS}
		data-way-address
	/>
{/snippet}

<!-- This machine: where the forward way begins, and where the listen way ends. -->
{#snippet machine()}
	<span class="inline-flex items-center gap-1.5 text-sm whitespace-nowrap text-fg" data-way-local>
		<span
			class="flex size-6 shrink-0 items-center justify-center rounded-full border border-accent bg-surface text-accent"
			aria-hidden="true"
		>
			<IconLaptop class="size-3.5" />
		</span>
		{t('thisMachine')}
	</span>
{/snippet}

<!-- Where the connections of a way that does not fork end. A branch is picked by its end too, to say how it goes on. -->
{#snippet ending(leg: Leg, pick: (() => void) | null)}
	{@render end(HERE, leg.preceded || leg.hops.length > 0, leg.owner ? '' : target, pick)}
{/snippet}

{#snippet end(way: string, through: boolean, address: string, pick: (() => void) | null)}
	{#if pick && !readonly}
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

<!-- What picks a row: a route by what it matches, the rest of a fork by saying so. Where the map is only read it picks nothing. -->
{#snippet node(
	mark: 'data-route-head' | 'data-rest-head',
	id: string,
	current: boolean,
	invalid: boolean,
	pick: () => void,
	body: Snippet
)}
	{#if readonly}
		<span
			class={['way-node way-still', mark === 'data-rest-head' && 'border-dashed']}
			{...{ [mark]: '' }}
		>
			{@render body()}
		</span>
	{:else}
		<button
			type="button"
			{id}
			class={['way-node', mark === 'data-rest-head' && 'border-dashed']}
			aria-current={current ? 'true' : undefined}
			data-invalid={invalid ? '' : undefined}
			{...{ [mark]: '' }}
			onclick={pick}
		>
			{@render body()}
		</button>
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
			{@render end(route.target, through, '', pick)}
		</span>
	{/if}
{/snippet}

<!-- The rows of the fork of a leg, in the order connections are tried against them: a line a route, and the connections none of them matches last. Where those go on through hops that fork again, their hops are a row, and the rows of that fork are under it, a level in. -->
{#snippet rowsOf(leg: Leg)}
	{@const rest = restOf(leg.routes)}
	{@const matching = rest ? leg.routes.slice(0, -1) : leg.routes}
	{@const through = leg.preceded || leg.hops.length > 0}
	{@const last = leg.routes.length - 1}
	{@const pickRest = () => onpick({ kind: 'rest', owner: restKey(leg) })}
	{@const pickRestTarget = () => onpick({ kind: 'rest', owner: restKey(leg) }, 'target')}
	{@const addRoute = () => onaddroute(leg, matching.length)}
	{#each matching as route, index (route.id)}
		{@const number = routeNumber(leg, index)}
		{@render adder(leg, index, `map-route-${route.id}-before`, t('routing.addBefore', { number }))}
		<li
			data-route={number}
			data-fork={leg.number}
			data-traced={traced.has(route.id) ? '' : undefined}
		>
			<div class="way-line">
				{#snippet matched()}
					<span class="sr-only">{t('routing.routeTitle', { number })}</span>
					<span class="font-mono text-fg-subtle" aria-hidden="true">{number}</span>
					<!-- Each ends in a blank, which shows nowhere and keeps them apart where they are read out. -->
					{#each conditionPieces(route) as piece, at (at)}
						{#if 'op' in piece}
							<span class="text-fg-subtle" data-condition-op={piece.op}>
								{piece.op === 'open'
									? '('
									: piece.op === 'close'
										? ')'
										: t(`routing.op.${piece.op}`)}{' '}
							</span>
						{:else}
							<span class="min-w-0 [overflow-wrap:anywhere] text-fg-muted">
								{tOr('routing.kind.' + piece.kind, piece.kind)}
								<span class="font-mono text-fg">{valuesOf(piece.values) || '…'}</span>{' '}
							</span>
						{/if}
					{:else}
						<span>{t('routing.allConnections')}</span>
					{/each}
					{#if routeInvalid(route, errors)}
						<span class="sr-only">{t('routing.needsFixing')}</span>
					{/if}
				{/snippet}
				{@render node(
					'data-route-head',
					`map-route-${route.id}`,
					isRoute(route),
					routeInvalid(route, errors),
					() => onpick({ kind: 'route', id: route.id }),
					matched
				)}
				{@render onward(
					leg,
					index,
					through,
					() => onpick({ kind: 'route', id: route.id }, 'target'),
					null
				)}
			</div>
			{#if route.target === WAY && route.routes.length}
				{@render branches(legOf(leg, index), 'ml-3')}
			{/if}
		</li>
	{/each}
	{@render adder(leg, matching.length, addId(leg), t('routing.addBeforeRest'))}
	{#if rest && rest.target === WAY && rest.routes.length}
		{@const onto = legOf(leg, last)}
		<!-- The connections no route matches go on: through these hops, to the fork under them, a level in as the fork of any route is. -->
		<li
			data-route-rest={onto.number}
			data-route-through
			data-fork={leg.number}
			data-traced={rest && traced.has(rest.id) ? '' : undefined}
		>
			<div class="way-line">
				{#snippet goesOn()}
					<span class="sr-only">{t('routing.others')}</span>
					<span class="font-mono text-fg-subtle">{onto.number}</span>
					<span>{t(onto.hops.length ? 'routing.goesOn' : 'routing.goesOnFork')}</span>
				{/snippet}
				{@render node(
					'data-rest-head',
					`${ownerKey(leg)}-map-rest`,
					isRest(leg),
					false,
					pickRest,
					goesOn
				)}
				{@render chain(onto, pickRestTarget, addRoute)}
			</div>
			{@render branches(onto, 'ml-3')}
		</li>
	{:else}
		<!-- The branch of the connections no route matches: always the last, and a route only once it does not just leave. -->
		<li
			data-route-rest={rest ? routeNumber(leg, last) : ''}
			data-fork={leg.number}
			data-traced={rest && traced.has(rest.id) ? '' : undefined}
		>
			<div class="way-line">
				{#snippet others()}
					{#if rest}
						<span class="font-mono text-fg-subtle">{routeNumber(leg, last)}</span>
					{/if}
					<span>{t('routing.others')}</span>
				{/snippet}
				{@render node(
					'data-rest-head',
					`${ownerKey(leg)}-map-rest`,
					isRest(leg),
					false,
					pickRest,
					others
				)}
				{#if rest}
					{@render onward(leg, last, through, pickRestTarget, addRoute)}
				{:else}
					<span class="way-step">
						{@render end(HERE, through, '', pickRestTarget)}
					</span>
				{/if}
			</div>
		</li>
	{/if}
{/snippet}

<!-- A place among the rows of a fork: a route is added there, tried before the row under it. -->
{#snippet adder(leg: Leg, index: number, id: string, label: string)}
	{#if !readonly}
		<li data-route-add={index} data-fork={leg.number}>
			<button
				type="button"
				{id}
				class="way-gap"
				aria-label={label}
				onclick={() => onaddroute(leg, index)}
				use:tooltip={label}
			>
				<IconSplit class="size-3" aria-hidden="true" />
			</button>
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
	<!-- Above this machine, the way the port is opened by: read down as connections come in, from the clients, on the side of the hop that binds the port, to this machine. -->
	<div class="way-line" data-way-line="listen">
		<span class="way-end" data-way-end="clients">
			<IconUsers class="size-3.5 shrink-0 text-fg-muted" aria-hidden="true" />
			{t('clients')}
			{#if address}
				{@render place(address)}
			{/if}
		</span>
		{#each entry.hops as hop, index (hop.id)}
			{@render gap(entry, entry.hops.length - index, null)}
			<span class="way-step">
				{@render chip(entry, hop, index)}
			</span>
		{/each}
		{@render gap(entry, 0, null)}
		<span class="way-step">
			{@render machine()}
		</span>
	</div>
	<!-- Below it, the way connections leave by. -->
	<div class="way-line" data-way-line="exit">
		{@render chain(trunk, null, null)}
	</div>
	{#if trunk.routes.length}
		{@render branches(trunk, 'ml-3')}
	{/if}
</div>
