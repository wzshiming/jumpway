<script lang="ts">
	import IconLoaderCircle from '~icons/lucide/loader-circle';
	import { runProbes, type ProbeName, type WayResults } from '../lib/checks';
	import Address from '../lib/components/inspect/Address.svelte';
	import ErrorBanner from '../lib/components/ui/ErrorBanner.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import { formatMs, type ViaEntry } from '../lib/diagnostics';
	import { t, type MessageKey } from '../lib/i18n.svelte';
	import {
		EXIT_REGIONS,
		EXIT_REGIONS_KEY,
		exitRegion,
		ipKind,
		mappedHost,
		type IPKind
	} from '../lib/netchecks';
	import type { DNSLeak, ExitIP } from '../lib/types';
	import Chips from './diagnostics/Chips.svelte';
	import RunButton from './diagnostics/RunButton.svelte';
	import WaySelect, { useWayPick, wayName } from './diagnostics/WaySelect.svelte';
	import { useChoice, useRun, useVias } from './diagnostics/probing.svelte';

	// Where a way leaves from, in full: the address services of each region see, the address and the DNS servers the sites
	// see, where UDP leaves from, and IPv6. Every request is JumpWay's, through the
	// way, and none is asked directly unless the way chosen is the direct one.
	const PROBES: readonly ProbeName[] = ['exits', 'dns', 'ip', 'udp', 'ipv6'];

	const probe = useVias();
	const runner = useRun();
	const running = $derived(runner.running);
	let checked = $state<ViaEntry | null>(null);
	let results = $state<WayResults>({});

	// The regions whose address services are asked: not everyone cares what every region sees.
	const regions = useChoice(EXIT_REGIONS_KEY, EXIT_REGIONS);
	const pick = useWayPick(() => (probe.vias ? probe.entries : []));

	async function run() {
		const way = pick.way ?? probe.entries[0];
		if (!way) return;
		await runner.start(async (signal) => {
			checked = way;
			results = Object.fromEntries(PROBES.map((name) => [name, null]));
			await runProbes(PROBES, way.via, signal, { regions: regions.keys }, (name, result) => {
				results = { ...results, [name]: result };
			});
		});
	}

	const exits = $derived(results.exits);
	const udp = $derived(results.udp);
	const ipv6 = $derived(results.ipv6);
	const KIND_LABELS: Record<IPKind, MessageKey> = {
		datacenter: 'exitsKindTagDatacenter',
		isp: 'exitsKindTagISP',
		unknown: 'exitsKindTagUnknown'
	};
</script>

{#snippet pending()}
	{#if running}
		<IconLoaderCircle
			class="size-4 text-fg-subtle motion-safe:animate-spin"
			aria-label={t('loading')}
		/>
	{:else}
		<span class="text-fg-subtle">—</span>
	{/if}
{/snippet}

{#snippet exitAddress(result: ExitIP | null | undefined)}
	{#if !result}
		{@render pending()}
	{:else if result.ip}
		<Address address={result.ip} class="font-mono text-[13px]" />
		{#if result.country || result.colo}
			<p class="mt-0.5 text-xs text-fg-muted">
				{[result.country, result.colo && t('leakColo', { colo: result.colo })]
					.filter(Boolean)
					.join(' · ')}
			</p>
		{/if}
	{:else}
		<p class="text-xs [overflow-wrap:anywhere] text-danger">{result.error}</p>
	{/if}
{/snippet}

{#snippet dnsServers(result: DNSLeak | null | undefined)}
	{#if !result}
		{@render pending()}
	{:else if result.servers?.length}
		<ul class="space-y-1.5">
			{#each result.servers as server (server.ip)}
				<li>
					<Address address={server.ip} class="font-mono text-[13px]" />
					{#if server.geo}<p class="text-xs text-fg-muted">{server.geo}</p>{/if}
				</li>
			{/each}
		</ul>
		{#if result.client_subnet}
			<p class="mt-1.5 text-xs text-fg-muted">
				{t('leakClientSubnet', { subnet: result.client_subnet.ip })}
			</p>
		{/if}
	{:else}
		<p class="text-xs [overflow-wrap:anywhere] text-danger">{result.error}</p>
	{/if}
{/snippet}

<PageHeader title={t('page.exits')} description={t('desc.page.exits')} help={t('help.page.exits')}>
	<RunButton
		{running}
		disabled={!probe.vias}
		label={checked ? t('leakRunAgain') : t('leakRun')}
		onclick={() => void run()}
		onstop={runner.stop}
	/>
</PageHeader>

{#if probe.error}
	<ErrorBanner error={probe.error} onretry={() => void probe.load()} />
{/if}

<div class="mb-4 flex flex-wrap items-start gap-x-6 gap-y-3">
	<WaySelect
		label={t('regionsWay')}
		entries={probe.entries}
		{pick}
		disabled={running}
		data-exits-way
	/>
	<Chips
		class="basis-full"
		legend={t('exitsRegions')}
		items={EXIT_REGIONS.map((region) => ({ key: region, label: t(`exitRegion.${region}`) }))}
		chosen={regions.keys}
		onpick={regions.toggle}
		disabled={running}
		data-exits-regions
	/>
</div>

{#if !checked}
	<p class="max-w-prose text-sm text-fg-muted" data-exits-intro>{t('exitsIntro')}</p>
{:else}
	<section class="band pt-0" aria-labelledby="exits-sources" data-exits-sources>
		<h2 id="exits-sources" class="band-title">{t('exitsSources', { way: wayName(checked) })}</h2>
		{#if exits?.error}
			<p class="text-sm text-danger">{exits.error}</p>
		{:else if !exits}
			{@render pending()}
		{:else}
			<div class="overflow-x-auto rounded-md border border-line bg-surface">
				<table class="w-full min-w-max text-sm">
					<thead>
						<tr class="border-b border-line text-left text-xs text-fg-muted">
							<th scope="col" class="px-4 py-2 font-medium">{t('exitsSource')}</th>
							<th scope="col" class="px-4 py-2 font-medium">{t('leakExitIP')}</th>
							<th scope="col" class="px-4 py-2 font-medium">{t('exitsLocation')}</th>
							<th scope="col" class="px-4 py-2 font-medium">{t('exitsOrg')}</th>
						</tr>
					</thead>
					<tbody class="divide-y divide-line">
						{#each exits.sources ?? [] as source (source.source)}
							<tr data-exits-source={source.source}>
								<td class="px-4 py-2">
									<p class="font-semibold text-fg">{source.source}</p>
									<p class="text-xs text-fg-muted">
										{t(`exitRegion.${exitRegion(source)}`)}
									</p>
								</td>
								{#if source.ip}
									<td class="px-4 py-2">
										<Address address={source.ip} class="font-mono text-[13px]" />
									</td>
									<td class="px-4 py-2 text-fg-muted"
										>{[source.country, source.location].filter(Boolean).join(' · ') || '—'}</td
									>
									<td class="px-4 py-2 text-fg-muted">
										{source.org || '—'}
										{#if source.org}
											<span class="tag ml-1">{t(KIND_LABELS[ipKind(source.org)])}</span>
										{/if}
									</td>
								{:else}
									<td colspan="3" class="px-4 py-2 text-xs [overflow-wrap:anywhere] text-danger"
										>{source.error}</td
									>
								{/if}
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</section>

	<section class="band" aria-labelledby="exits-details" data-exits-details>
		<h2 id="exits-details" class="band-title">{t('exitsDetails')}</h2>
		<dl
			class="grid grid-cols-[minmax(6rem,auto)_minmax(0,1fr)] rounded-md border border-line bg-surface px-4"
		>
			<dt class="py-3 pr-4 text-xs font-medium text-fg-muted">{t('leakExitIP')}</dt>
			<dd class="min-w-0 py-3 pr-4" data-exits-ip>{@render exitAddress(results.ip)}</dd>
			<dt class="border-t border-line py-3 pr-4 text-xs font-medium text-fg-muted">
				{t('leakDNSServers')}
			</dt>
			<dd class="min-w-0 border-t border-line py-3 pr-4" data-exits-dns>
				{@render dnsServers(results.dns)}
			</dd>
			<dt class="border-t border-line py-3 pr-4 text-xs font-medium text-fg-muted">
				{t('udpTitle')}
			</dt>
			<dd class="min-w-0 border-t border-line py-3 pr-4" data-exits-udp>
				{#if !udp}
					{@render pending()}
				{:else if udp.error}
					<p class="text-xs [overflow-wrap:anywhere] text-danger">{udp.error}</p>
				{:else}
					{#if udp.nat}
						<p class="mb-1 text-sm text-fg">
							{t(udp.nat === 'cone' ? 'udpCone' : 'udpSymmetric')}
						</p>
					{/if}
					<ul class="space-y-1">
						{#each udp.mappings ?? [] as mapping (mapping.server)}
							<li class="text-xs text-fg-muted">
								{#if mapping.mapped}
									<Address
										address={mappedHost(mapping.mapped)}
										class="font-mono text-[13px] text-fg"
									/>
									· {mapping.server} · {formatMs(mapping.rtt)} ms
								{:else}
									<span class="text-danger">{mapping.error}</span> · {mapping.server}
								{/if}
							</li>
						{/each}
					</ul>
				{/if}
			</dd>
			<dt class="border-t border-line py-3 pr-4 text-xs font-medium text-fg-muted">IPv6</dt>
			<dd class="min-w-0 border-t border-line py-3 pr-4" data-exits-ipv6>
				{#if !ipv6}
					{@render pending()}
				{:else if ipv6.ip}
					<Address address={ipv6.ip} class="font-mono text-[13px]" />
				{:else}
					<p class="text-xs text-fg-muted">{t('ipv6NoneShort')}</p>
				{/if}
			</dd>
		</dl>
	</section>
{/if}
