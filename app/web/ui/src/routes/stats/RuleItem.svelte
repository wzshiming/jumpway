<script lang="ts">
	import ChainFlow, { type HopStage } from '../../lib/components/rules/ChainFlow.svelte';
	import ForkTree from '../../lib/components/rules/ForkTree.svelte';
	import VirtualPeers from '../../lib/components/rules/VirtualPeers.svelte';
	import Disclosure from '../../lib/components/stats/Disclosure.svelte';
	import HopDetail from '../../lib/components/stats/HopDetail.svelte';
	import RuleTargets from '../../lib/components/stats/RuleTargets.svelte';
	import TrafficDetail from '../../lib/components/stats/TrafficDetail.svelte';
	import Address from '../../lib/components/inspect/Address.svelte';
	import StatusChip from '../../lib/components/ui/StatusChip.svelte';
	import { DASH } from '../../lib/format';
	import { t } from '../../lib/i18n.svelte';
	import { statsRoute } from '../../lib/routes';
	import { isForward } from '../../lib/rule';
	import { list } from '../../lib/list';
	import { countRoutes, outlineRoutes } from '../../lib/ruleRoutes';
	import { statsChip, statsForwardOf, statsWayOf, type StatsRow } from '../../lib/statsRows';
	import { trend } from '../../lib/trend.svelte';
	import type { Rule } from '../../lib/types';
	import { normalizeWay } from '../../lib/way';

	// One rule's statistics: its identity, addresses and traffic stay visible; the expansion shows
	// its chain hop by hop.
	interface Props {
		row: StatsRow;
		// Every configured rule, for virtual peer links; null while unknown.
		rules: readonly Rule[] | null;
		// Where the rule listens and forwards, as the page filters by them.
		address: string;
		target: string;
		expanded: boolean;
		ontoggle: (name: string) => void;
		// The toggle button, for focusing the item by name.
		toggle?: HTMLButtonElement | null;
	}

	let {
		row,
		rules,
		address,
		target,
		expanded,
		ontoggle,
		toggle = $bindable(null)
	}: Props = $props();

	const chip = $derived(statsChip(row));
	const entry = $derived(row.entry);
	// The hops of the forward way, and those of the ways of the routes that fork it.
	const forward = $derived(statsForwardOf(entry?.forward, row.rule?.forward));
	const remote = $derived(
		row.runtime?.remote ?? (row.rule ? normalizeWay(row.rule.listen.way).length > 0 : false)
	);
</script>

{#snippet hopDetail(stage: HopStage)}
	<HopDetail {entry} {stage} />
{/snippet}
{#snippet forkDetail()}
	<!-- The fork as the tree it is; the line that goes on down to the targets is what no route matches. -->
	<ForkTree
		routes={outlineRoutes(row.rule?.forward.routes)}
		preceded={forward.way.length > 0}
		rest={false}
	/>
	{#if forward.branches.length}
		<p class="mt-2 text-xs text-fg-muted">{t('routing.branchHops')}</p>
		<ul class="mt-1.5 space-y-3">
			{#each forward.branches as branch (branch.hop.index)}
				<li data-branch-hop={branch.hop.index}>
					<p class="text-xs text-fg-muted">
						{t('hop', { number: branch.hop.index + 1 })}{#if branch.route}
							&nbsp;&middot; {t('routing.routeTitle', { number: branch.route })}{/if}
					</p>
					<HopDetail
						{entry}
						stage={{
							role: 'forward',
							index: branch.hop.index,
							urls: list(branch.hop.urls).map((url) => url.url)
						}}
					/>
				</li>
			{/each}
		</ul>
	{/if}
{/snippet}
{#snippet targetsDetail()}
	<RuleTargets name={row.name} {entry} {target} />
{/snippet}
<Disclosure
	prefix="stats-details"
	name={row.name}
	open={expanded}
	ontoggle={() => ontoggle(row.name)}
	data-rule={row.name}
	bind:toggle
>
	{#snippet identity()}
		<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
			<a
				href={statsRoute('stats', row.name)}
				class="relative z-10 min-w-0 text-[15px] font-semibold [overflow-wrap:anywhere] text-fg hover:text-accent"
			>
				{row.name}
			</a>
			<StatusChip state={chip.state} label={chip.label} />
		</div>
		{#if row.rule}
			<p class="mt-0.5 text-xs text-fg-muted" data-mode>
				{isForward(row.rule) ? t('portForward') : t('proxy')}{#if remote}
					&nbsp;&middot; {t('remote')}{/if}
			</p>
		{/if}
	{/snippet}
	{#snippet detail()}
		<div class="text-[13px] text-fg" data-address>
			<p><Address address={address || DASH} /></p>
			{#if target}
				<p class="text-xs text-fg-muted">&rarr; <Address address={target} /></p>
			{/if}
		</div>
		{#if row.rule?.listen.virtual}
			<VirtualPeers side="listen" channel={row.rule.listen.virtual} {rules} self={row.name} />
		{/if}
		{#if row.rule?.forward.virtual}
			<VirtualPeers side="forward" channel={row.rule.forward.virtual} {rules} self={row.name} />
		{/if}
	{/snippet}
	{#snippet stats()}
		<TrafficDetail
			stats={entry?.stats}
			connectionsHref={statsRoute('connections', row.name)}
			trend={trend.of(row.name)}
		/>
	{/snippet}
	<ChainFlow
		layout="timeline"
		listenWay={statsWayOf(entry?.listen, row.rule?.listen.way)}
		forwardWay={forward.way}
		forks={countRoutes(row.rule?.forward.routes)}
		{forkDetail}
		{target}
		{address}
		hop={hopDetail}
		targetDetail={targetsDetail}
		targetTitle={t('targets')}
	/>
</Disclosure>
