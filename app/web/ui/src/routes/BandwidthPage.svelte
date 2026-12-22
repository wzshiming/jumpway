<script lang="ts">
	import { SvelteMap } from 'svelte/reactivity';
	import Banner from '../lib/components/ui/Banner.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import {
		bandwidthLevel,
		formatMB,
		formatMbps,
		uploadSize,
		type ViaEntry
	} from '../lib/diagnostics';
	import { t, type MessageKey } from '../lib/i18n.svelte';
	import { BANDWIDTH_SOURCES, CLOUDFLARE_SOURCE, type BandwidthSource } from '../lib/regions';
	import type { Bandwidth } from '../lib/types';
	import Chips from './diagnostics/Chips.svelte';
	import Matrix, { type MatrixRow } from './diagnostics/Matrix.svelte';
	import MatrixCell from './diagnostics/MatrixCell.svelte';
	import RunButton from './diagnostics/RunButton.svelte';
	import SizeSelect, { useSize } from './diagnostics/SizeSelect.svelte';
	import ViasSection from './diagnostics/ViasSection.svelte';
	import WaySelect, { useWayPick } from './diagnostics/WaySelect.svelte';
	import {
		probeBandwidth,
		useAreas,
		useChoice,
		useExitPlaces,
		useRun,
		useSignal,
		useVias
	} from './diagnostics/probing.svelte';

	// The speed of one way: to and from Cloudflare's nearest data center, then the download from every region of every
	// provider that offers a file, a row a region, a column a provider. One transfer at a time, as two would share the
	// line they measure.
	const vias = useVias();

	// The providers that offer a file: Cloudflare's nearest data center, then those with files in regions.
	const PROVIDERS = [...new Set(BANDWIDTH_SOURCES.map((source) => source.provider))];
	const NEAREST = 'nearest';
	const NEAREST_UP = 'nearest-up';

	interface Row extends MatrixRow {
		// The file of each provider in the row, the first city it has there.
		sources: Map<string, BandwidthSource>;
		direction: 'download' | 'upload';
	}

	const size = useSize();
	const pick = useWayPick(() => (vias.vias ? vias.entries : []));
	const providers = useChoice('jumpway.bandwidth.providers', PROVIDERS);
	const areas = useAreas();
	const signal = useSignal();
	const results = new SvelteMap<string, Bandwidth>();
	// Cloudflare's nearest data center is wherever the exit of the way is: its cell names it.
	const places = useExitPlaces(signal);
	// The cell being measured.
	let current = $state<string | null>(null);
	const runner = useRun();

	const columns = $derived(
		PROVIDERS.filter((provider) => providers.keys.includes(provider)).map((key) => ({ key }))
	);
	const zoneOf = (source: BandwidthSource) => source.key.slice(source.key.indexOf(':') + 1);
	const rows: Row[] = $derived([
		{
			key: NEAREST,
			label: t('regionsAnycast'),
			detail: t('bandwidthDownload'),
			sources: new Map([[CLOUDFLARE_SOURCE.provider, CLOUDFLARE_SOURCE]]),
			direction: 'download' as const
		},
		{
			key: NEAREST_UP,
			label: t('regionsAnycast'),
			detail: t('bandwidthUpload'),
			sources: new Map([[CLOUDFLARE_SOURCE.provider, CLOUDFLARE_SOURCE]]),
			direction: 'upload' as const
		},
		...areas.regions
			.map((region) => {
				const sources = new Map<string, BandwidthSource>();
				for (const source of BANDWIDTH_SOURCES) {
					if (source.region === region && !sources.has(source.provider)) {
						sources.set(source.provider, source);
					}
				}
				return {
					key: region as string,
					label: t(('region.' + region) as MessageKey),
					detail: '',
					sources,
					direction: 'download' as const
				};
			})
			.filter((row) => row.sources.size > 0)
	]);
	const cellKey = (row: Row, source: BandwidthSource, way: ViaEntry) =>
		[row.direction, source.key, way.key].join('\u0000');
	const resultOf = (row: Row, source: BandwidthSource | undefined) =>
		source && pick.way ? results.get(cellKey(row, source, pick.way)) : undefined;

	// The region a provider downloads fastest from through the way.
	function fastest(column: { key: string }): string {
		let found: { row: Row; mbps: number } | null = null;
		for (const row of rows) {
			const result =
				row.key === NEAREST || row.key === NEAREST_UP
					? undefined
					: resultOf(row, row.sources.get(column.key));
			if (result && !result.error && (!found || result.mbps > found.mbps)) {
				found = { row, mbps: result.mbps };
			}
		}
		return found
			? t('bandwidthFastestRegion', { region: found.row.label, mbps: formatMbps(found.mbps) })
			: '';
	}

	async function run(cells: readonly (readonly [Row, BandwidthSource])[]) {
		const way = pick.way;
		if (!way) return;
		await runner.start(async (signal) => {
			try {
				for (const [row, source] of cells) {
					if (signal.aborted) return;
					current = cellKey(row, source, way);
					if (source.key === CLOUDFLARE_SOURCE.key) void places.locate(way);
					const bytes = row.direction === 'upload' ? uploadSize(size.bytes) : size.bytes;
					const result = await probeBandwidth(way, row.direction, bytes, signal, source.download);
					if (result) results.set(current, result);
				}
			} finally {
				current = null;
			}
		});
	}

	// Region by region, so that a row fills in at once.
	const testAll = () =>
		run(
			rows.flatMap((row) =>
				columns.flatMap((column) => {
					const source = row.sources.get(column.key);
					return source ? [[row, source] as const] : [];
				})
			)
		);

	function cellTitle(row: Row, source: BandwidthSource): string {
		const result = resultOf(row, source);
		const value = !result
			? '—'
			: result.error
				? '✕ ' + result.error
				: formatMbps(result.mbps) + ' Mbps · ' + formatMB(result.bytes) + ' MB';
		const label = row.detail ? row.label + ' ' + row.detail : row.label;
		return label + ' · ' + (source.download ?? source.provider) + ': ' + value;
	}
</script>

<PageHeader
	title={t('page.bandwidth')}
	description={t('desc.page.bandwidth')}
	help={t('help.bandwidthRegions')}
>
	<RunButton
		running={runner.running}
		disabled={!pick.way || columns.length === 0}
		onclick={() => void testAll()}
		onstop={runner.stop}
	/>
</PageHeader>

<ViasSection
	label={t('page.bandwidth')}
	loaded={!!vias.vias}
	loadError={vias.error}
	onretry={() => void vias.load()}
	data-bandwidth-regions
>
	{#snippet intro()}
		<Banner kind="info" title={t('bandwidthDataTitle')} message={t('bandwidthRegionsDataHint')} />
	{/snippet}
	<div class="mb-4 flex flex-wrap items-start gap-x-6 gap-y-3">
		<WaySelect
			label={t('regionsWay')}
			entries={vias.entries}
			{pick}
			disabled={runner.running}
			data-bandwidth-way
		/>
		<SizeSelect
			{size}
			disabled={runner.running}
			option={(bytes) =>
				t('bandwidthSizeOption', { down: formatMB(bytes), up: formatMB(uploadSize(bytes)) })}
		/>
		<Chips
			legend={t('regionsProviders')}
			items={PROVIDERS.map((provider) => ({ key: provider, label: provider }))}
			chosen={providers.keys}
			onpick={providers.toggle}
			disabled={runner.running}
			data-bandwidth-providers
		/>
		<Chips
			class="basis-full"
			legend={t('regionsAreas')}
			items={areas.items}
			chosen={areas.keys}
			onpick={areas.toggle}
			disabled={runner.running}
			data-bandwidth-areas
		/>
	</div>

	<Matrix corner={t('regionsRegion')} {rows} {columns} note={fastest}>
		{#snippet head(column)}
			<p class="text-sm font-semibold text-fg">{column.key}</p>
		{/snippet}
		{#snippet cell(row, column)}
			{@const source = row.sources.get(column.key)}
			{@const result = resultOf(row, source)}
			{#if !source}
				<span class="text-fg-subtle" aria-hidden="true">·</span>
			{:else}
				<MatrixCell
					busy={!!pick.way && current === cellKey(row, source, pick.way)}
					level={result ? bandwidthLevel(result) : null}
					value={result ? formatMbps(result.mbps) : ''}
					unit="Mbps"
					sub={source.key === CLOUDFLARE_SOURCE.key
						? pick.way
							? places.get(pick.way)
							: ''
						: zoneOf(source)}
					title={cellTitle(row, source)}
					disabled={runner.running}
					onclick={() => void run([[row, source]])}
				/>
			{/if}
		{/snippet}
	</Matrix>
</ViasSection>
