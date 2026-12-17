<script lang="ts">
	import DirectionArrow from '../../lib/components/stats/DirectionArrow.svelte';
	import Sparkline from '../../lib/components/stats/Sparkline.svelte';
	import HelpTip from '../../lib/components/ui/HelpTip.svelte';
	import Time from '../../lib/components/ui/Time.svelte';
	import { TEXT_CLASSES } from '../../lib/components/ui/StatusChip.svelte';
	import { DASH, formatBytes, formatCount, formatRate } from '../../lib/format';
	import { sumStats } from '../../lib/hosts';
	import { around, t, type MessageKey } from '../../lib/i18n.svelte';
	import { statsSummary } from '../../lib/stats.svelte';
	import { countRuleStates, status, type RuleCardState } from '../../lib/status.svelte';
	import { DIRECTIONS, type Direction } from '../../lib/traffic';
	import { trend } from '../../lib/trend.svelte';
	import { list } from '../../lib/list';
	import type { Rule } from '../../lib/types';

	// The overview's headline figures: rules by state, connections, current rate and total traffic.
	interface Props {
		// The configured rules; null while they load.
		rules: Rule[] | null;
	}

	let { rules }: Props = $props();

	const counts = $derived(countRuleStates(rules, status.data?.rules));
	// The states other than running, most severe first; zero counts are left out.
	const STATE_SEGMENTS: readonly { state: RuleCardState; label: MessageKey }[] = [
		{ state: 'stopped', label: 'stopped' },
		{ state: 'retrying', label: 'retryingLabel' },
		{ state: 'unknown', label: 'checking' },
		{ state: 'disabled', label: 'disabled' }
	];
	const segments = $derived(
		STATE_SEGMENTS.filter((segment) => counts[segment.state] > 0).map((segment) => ({
			...segment,
			count: counts[segment.state]
		}))
	);
	const totals = $derived(
		statsSummary.data ? sumStats(list(statsSummary.data.rules).map((rule) => rule.stats)) : null
	);
	// The time sits mid-sentence: the words around it are rendered apart so only it carries the tooltip.
	const sinceWords = $derived(around('sinceTime', 'time'));
</script>

{#snippet kpiLabel(label: string, help: string)}
	<p class="flex items-center gap-1 text-xs text-fg-muted">
		{label}
		<HelpTip concept={label} text={help} />
	</p>
{/snippet}

{#snippet stateDot(state: RuleCardState)}
	<span
		class="size-1.5 shrink-0 self-center rounded-full bg-current {TEXT_CLASSES[state]}"
		aria-hidden="true"
	></span>
{/snippet}

{#snippet directional(kpi: string, value: (direction: Direction) => string)}
	<dl class="mt-1 space-y-0.5 font-mono text-[15px] tabular-nums" data-kpi={kpi}>
		{#each DIRECTIONS as direction (direction.key)}
			<div class="flex items-center gap-1.5">
				<dt class="inline-flex">
					<DirectionArrow {direction} />
					<span class="sr-only">{t(direction.label)}</span>
				</dt>
				<!-- As wide as the longest rate ("1023.9 KB/s"), so whatever follows the values holds still. -->
				<dd class="min-w-[11ch]">{value(direction)}</dd>
			</div>
		{/each}
	</dl>
{/snippet}

<!-- @container: four columns once the content beside the sidebar is 42rem wide; else a 2×2 grid. -->
<div class="@container">
	<section
		class="grid grid-cols-2 gap-x-6 gap-y-5 border-b border-line pb-5 @2xl:grid-cols-4"
		aria-label={t('overview')}
	>
		<div>
			{@render kpiLabel(t('rules'), t('help.kpi.rules'))}
			<p class="mt-1 flex flex-wrap items-baseline gap-x-2" data-kpi="rules">
				<span class="font-mono text-2xl leading-none tabular-nums">
					{status.data ? counts.running : DASH}
				</span>
				<span class="inline-flex items-baseline gap-1 text-xs text-fg-muted"
					>{@render stateDot('running')}{t('running')}</span
				>
			</p>
			<!-- A segment carries its trailing separator and never wraps: lines break only between segments. -->
			<p class="mt-1.5 text-xs text-fg-muted" data-kpi="rule-states">
				<span class="whitespace-nowrap"
					>{t('rulesConfigured', {
						total: counts.total
					})}{#if segments.length}&nbsp;&middot;{/if}</span
				>{#each segments as segment, index (segment.state)}
					{' '}<span class="whitespace-nowrap"
						><span class="inline-flex items-baseline gap-1" data-rule-state={segment.state}
							>{@render stateDot(segment.state)}{t('stateCount', {
								count: segment.count,
								state: t(segment.label)
							})}</span
						>{#if index < segments.length - 1}&nbsp;&middot;{/if}</span
					>{/each}
			</p>
		</div>
		<div>
			{@render kpiLabel(t('activeConnections'), t('help.kpi.active'))}
			<p class="mt-1 font-mono text-2xl leading-none tabular-nums" data-kpi="active">
				{totals ? formatCount(totals.active) : DASH}
			</p>
			<p class="mt-1.5 text-xs text-fg-muted" data-kpi="connections-total">
				{#if totals}
					{t('connectionsTotal', { total: formatCount(totals.total) })}&nbsp;&middot;
					{sinceWords[0]}<Time value={statsSummary.data?.since} mode="short" />{sinceWords[1]}
				{:else}
					{DASH}
				{/if}
			</p>
		</div>
		<div>
			{@render kpiLabel(t('currentRate'), t('help.kpi.rate'))}
			<!-- The line needs a tile about 200px wide: from 27rem in two columns, from 55rem in four; hidden in between and on phones. -->
			<div class="flex items-center gap-3">
				{@render directional('rate', (direction) =>
					totals ? formatRate(totals[direction.rate]) : DASH
				)}
				<Sparkline
					series={trend.total}
					class="hidden h-10 w-16 shrink-0 @[27rem]:block @2xl:hidden @[55rem]:block"
				/>
			</div>
		</div>
		<div>
			{@render kpiLabel(t('totalTraffic'), t('help.kpi.total'))}
			{@render directional('total', (direction) =>
				totals ? formatBytes(totals[direction.total]) : DASH
			)}
		</div>
	</section>
</div>
