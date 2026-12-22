<script lang="ts">
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import { formatMs, latencyLevel, latencyOf, runPool } from '../lib/diagnostics';
	import { t, type MessageKey } from '../lib/i18n.svelte';
	import {
		ANYCAST_TARGETS,
		DEFAULT_PROVIDERS,
		PROVIDERS,
		REGION_TARGETS,
		type Provider,
		type RegionTarget
	} from '../lib/regions';
	import type { Latency } from '../lib/types';
	import Chips from './diagnostics/Chips.svelte';
	import Matrix, { type MatrixRow } from './diagnostics/Matrix.svelte';
	import MatrixCell from './diagnostics/MatrixCell.svelte';
	import RunButton from './diagnostics/RunButton.svelte';
	import ViasSection from './diagnostics/ViasSection.svelte';
	import WaySelect, { useWayPick } from './diagnostics/WaySelect.svelte';
	import {
		useAreas,
		useChoice,
		useExitPlaces,
		useLatencyGrid,
		useRun,
		useSignal,
		useVias
	} from './diagnostics/probing.svelte';

	// How far one way is from every region of every provider: a row a region, a column a provider, each cell the
	// fastest of that provider's endpoints there. The endpoints are many, so many go at once.
	const CONCURRENCY = 16;

	interface Row extends MatrixRow {
		// The endpoints of the row, by provider.
		targets: Map<string, RegionTarget[]>;
		// An address every region answers: its row is no region to be nearest.
		anycast?: boolean;
	}

	const vias = useVias();
	const pick = useWayPick(() => (vias.vias ? vias.entries : []));
	const providers = useChoice(
		'jumpway.regions.providers',
		PROVIDERS.map((provider) => provider.key),
		DEFAULT_PROVIDERS
	);
	const areas = useAreas();
	const signal = useSignal();
	const grid = useLatencyGrid(signal);
	// The nearest edge is wherever the exit of the way is: its row names that place.
	const places = useExitPlaces(signal);
	const runner = useRun();

	const columns = $derived(PROVIDERS.filter((provider) => providers.keys.includes(provider.key)));
	const byProvider = (targets: readonly RegionTarget[]) => {
		const map = new Map<string, RegionTarget[]>();
		for (const target of targets) {
			map.set(target.provider, [...(map.get(target.provider) ?? []), target]);
		}
		return map;
	};
	const rows = $derived<Row[]>([
		{
			key: 'anycast',
			label: t('regionsAnycast'),
			detail: t('regionsAnycastHint'),
			targets: byProvider(ANYCAST_TARGETS),
			anycast: true
		},
		...areas.regions.map((region) => {
			const targets = REGION_TARGETS.filter((target) => target.region === region);
			return {
				key: region as string,
				label: t(('region.' + region) as MessageKey),
				detail: t('regionsEndpoints', { count: targets.length }),
				targets: byProvider(targets)
			};
		})
	]);
	const cellTargets = (row: Row, provider: Provider) => row.targets.get(provider.key) ?? [];

	// The fastest answer of a provider in a row through the way, or a failure when none answered.
	function best(row: Row, provider: Provider): { target: RegionTarget; result: Latency } | null {
		const way = pick.way;
		if (!way) return null;
		let found: { target: RegionTarget; result: Latency } | null = null;
		for (const target of cellTargets(row, provider)) {
			const result = grid.get(target.url, way);
			if (!result) continue;
			const ms = latencyOf(result);
			const bestMs = found ? latencyOf(found.result) : null;
			if (!found || (ms !== null && (bestMs === null || ms < bestMs))) found = { target, result };
		}
		return found;
	}

	// The region of a provider that answers the way soonest.
	function nearest(provider: Provider): string {
		let found: { row: Row; ms: number } | null = null;
		for (const row of rows) {
			if (row.anycast) continue;
			const ms = latencyOf(best(row, provider)?.result);
			if (ms !== null && (!found || ms < found.ms)) found = { row, ms };
		}
		return found ? t('regionsNearest', { region: found.row.label, ms: formatMs(found.ms) }) : '';
	}

	async function probeCell(row: Row, provider: Provider) {
		const way = pick.way;
		if (!way) return;
		if (row.anycast) void places.locate(way);
		await runPool(cellTargets(row, provider), CONCURRENCY, (target) => grid.probe(target.url, way));
	}

	async function testAll() {
		const way = pick.way;
		if (!way) return;
		await runner.start(async (signal) => {
			void places.locate(way);
			// Region by region, so that a row fills in at once.
			const targets = rows.flatMap((row) =>
				columns.flatMap((provider) => cellTargets(row, provider))
			);
			await runPool(targets, CONCURRENCY, (target) => grid.probe(target.url, way, signal), signal);
		});
	}

	// Every endpoint of a cell and what it answered.
	const cellTitle = (row: Row, provider: Provider): string =>
		row.label +
		' · ' +
		provider.name +
		'\n' +
		cellTargets(row, provider)
			.map((target) => {
				const result = pick.way && grid.get(target.url, pick.way);
				const value = !result
					? '—'
					: latencyOf(result) === null
						? '✕ ' + (result.error ?? '')
						: formatMs(latencyOf(result)) + ' ms';
				return target.zone + ': ' + value;
			})
			.join('\n');
</script>

<PageHeader
	title={t('page.latency')}
	description={t('desc.latencyRegions')}
	help={t('help.latencyRegions')}
>
	<RunButton
		running={runner.running}
		disabled={!pick.way || columns.length === 0}
		onclick={() => void testAll()}
		onstop={runner.stop}
	/>
</PageHeader>

<ViasSection
	label={t('page.latency')}
	loaded={!!vias.vias}
	loadError={vias.error}
	onretry={() => void vias.load()}
	data-regions
>
	<div class="mb-4 flex flex-wrap items-start gap-x-6 gap-y-3">
		<WaySelect
			label={t('regionsWay')}
			entries={vias.entries}
			{pick}
			disabled={runner.running}
			data-regions-way
		/>
		<Chips
			class="min-w-0 flex-1 basis-96"
			legend={t('regionsProviders')}
			items={PROVIDERS.map((provider) => ({ key: provider.key, label: provider.name }))}
			chosen={providers.keys}
			onpick={providers.toggle}
			data-regions-providers
		/>
		<Chips
			class="basis-full"
			legend={t('regionsAreas')}
			items={areas.items}
			chosen={areas.keys}
			onpick={areas.toggle}
			disabled={runner.running}
			data-regions-areas
		/>
	</div>

	<Matrix corner={t('regionsRegion')} {rows} {columns} note={nearest}>
		{#snippet head(provider)}
			<p class="text-sm font-semibold text-fg">{provider.name}</p>
		{/snippet}
		{#snippet cell(row, provider)}
			{@const targets = cellTargets(row, provider)}
			{@const found = best(row, provider)}
			{#if targets.length === 0}
				<span class="text-fg-subtle" aria-hidden="true">·</span>
			{:else}
				<MatrixCell
					busy={!!pick.way && targets.some((target) => grid.busy(target.url, pick.way!))}
					level={found ? latencyLevel(found.result) : null}
					value={formatMs(latencyOf(found?.result))}
					unit="ms"
					sub={!found
						? ''
						: row.anycast
							? pick.way
								? places.get(pick.way)
								: ''
							: found.target.zone}
					title={cellTitle(row, provider)}
					onclick={() => void probeCell(row, provider)}
				/>
			{/if}
		{/snippet}
	</Matrix>
</ViasSection>
