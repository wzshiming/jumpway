<script lang="ts">
	import IconCable from '~icons/lucide/cable';
	import IconChevronRight from '~icons/lucide/chevron-right';
	import IconGlobe from '~icons/lucide/globe';
	import IconLaptop from '~icons/lucide/laptop';
	import IconServer from '~icons/lucide/server';
	import { tooltip } from '../../actions/tooltip.svelte';
	import { redactURL } from '../../format';
	import { t } from '../../i18n.svelte';
	import { hopHost, routeSummary, type RouteHop } from '../../rule';
	import type { Rule } from '../../types';
	import HelpTip from '../ui/HelpTip.svelte';
	import VirtualPeers from './VirtualPeers.svelte';

	// The overview card's route, top to bottom in the order a connection travels:
	// entry → listen chain (remote entries only) → this machine → exit chain → target.
	interface Props {
		rule: Rule;
		// Every configured rule, for virtual peer links; null while unknown.
		rules: readonly Rule[] | null;
		// The listen address and target as the runtime reports them, else as configured.
		address: string;
		target: string;
	}

	let { rule, rules, address, target }: Props = $props();

	const route = $derived(routeSummary(rule));
	const remote = $derived(route.entry === 'remote');
	const entryLabel = $derived(
		route.entry === 'remote'
			? t('routeEntryRemote', { host: hopHost(route.listenHops[0].urls[0] ?? '') })
			: route.entry === 'virtual'
				? t('routeEntryVirtual')
				: t('routeEntryLocal')
	);
	const targetLabel = $derived(
		route.exit === 'proxy'
			? t('routeTargetProxy')
			: route.exit === 'virtual'
				? t('routeTargetVirtual')
				: t('routeTarget')
	);
	const count = (hops: readonly RouteHop[]) =>
		hops.length === 1 ? t('hopCountOne') : t('hopCount', { count: hops.length });
	const hopTip = (hop: RouteHop) => [hop.title, ...hop.urls.map(redactURL)].join('\n');
</script>

<!-- One rail: node markers on it, a link segment between them; a dashed rail is a listen chain, which carries connections back in from a remote entry. -->
{#snippet marker(kind: 'local' | 'remote' | 'virtual' | 'target', below: 'solid' | 'dashed' | null)}
	<span class="flex flex-col items-center" aria-hidden="true">
		<span
			class="flex size-6 shrink-0 items-center justify-center rounded-full border bg-surface {kind ===
			'local'
				? 'border-accent text-accent'
				: 'border-line-strong text-fg-muted'}"
		>
			{#if kind === 'local'}
				<IconLaptop class="size-3.5" />
			{:else if kind === 'remote'}
				<IconServer class="size-3.5" />
			{:else if kind === 'virtual'}
				<IconCable class="size-3.5" />
			{:else}
				<IconGlobe class="size-3.5" />
			{/if}
		</span>
		{#if below}
			{@render rail(below)}
		{/if}
	</span>
{/snippet}

{#snippet rail(style: 'solid' | 'dashed')}
	<span
		class="w-0 flex-1 border-l {style === 'dashed'
			? 'border-dashed border-fg-subtle'
			: 'border-line-strong'}"
	></span>
{/snippet}

{#snippet segment(
	role: 'listen' | 'forward',
	hops: readonly RouteHop[],
	label: string,
	help: string
)}
	<li class="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-2.5" data-route-segment={role}>
		<!-- A column, like the marker's: flex-1 then grows the rail down, not across, so it stays under the circles' centre. -->
		<span class="flex flex-col items-center" aria-hidden="true">
			{@render rail(role === 'listen' ? 'dashed' : 'solid')}
		</span>
		<div class="min-w-0 pb-2 text-xs text-fg-muted">
			<p class="flex items-center gap-1">
				<span>{label} &middot; {hops.length ? count(hops) : t('direct')}</span>
				<HelpTip concept={label} text={help} />
			</p>
			{#if hops.length}
				<!-- Chips in the order connections pass them; the tooltip names the hop's role and every URL. -->
				<ol class="mt-1 flex flex-wrap items-center gap-y-1" aria-label={label}>
					{#each hops as hop, index (index)}
						<li class="flex min-w-0 items-center" data-route-hop>
							{#if index > 0}
								<IconChevronRight
									class="mx-0.5 size-3 shrink-0 text-fg-subtle"
									aria-hidden="true"
								/>
							{/if}
							<span
								class="max-w-[12rem] truncate rounded border border-line bg-surface-2 px-1.5 py-px font-mono text-[12px] text-fg"
								use:tooltip={hopTip(hop)}>{hop.label}</span
							>
						</li>
					{/each}
				</ol>
			{/if}
		</div>
	</li>
{/snippet}

<ol class="text-sm" aria-label={t('chain')} data-route>
	<li class="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-2.5" data-route-node="entry">
		{@render marker(route.entry, remote ? 'dashed' : 'solid')}
		<div class="min-w-0 pb-2">
			<p class="flex items-center gap-1 text-xs text-fg-muted">
				<span class="[overflow-wrap:anywhere]">{entryLabel}</span>
				<HelpTip concept={t('listen')} text={t('help.route.entry')} />
			</p>
			<p class="font-mono text-[13px] [overflow-wrap:anywhere]" data-route-address>
				{address}
			</p>
			{#if rule.listen.virtual}
				<VirtualPeers side="listen" channel={rule.listen.virtual} {rules} self={rule.name} />
			{/if}
		</div>
	</li>
	{#if remote}
		{@render segment(
			'listen',
			route.listenHops,
			t('routeListenChain'),
			t('help.route.listenChain')
		)}
		<li class="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-2.5" data-route-node="local">
			{@render marker('local', 'solid')}
			<p class="min-w-0 pt-0.5 pb-2 text-xs text-fg-muted">{t('thisMachine')}</p>
		</li>
	{/if}
	{@render segment('forward', route.exitHops, t('routeExitChain'), t('help.route.exitChain'))}
	<li class="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-2.5" data-route-node="target">
		{@render marker(route.exit === 'virtual' ? 'virtual' : 'target', null)}
		<div class="min-w-0">
			<p class="flex items-center gap-1 text-xs text-fg-muted">
				<span>{targetLabel}</span>
				<HelpTip concept={t('target')} text={t('help.route.target')} />
			</p>
			{#if route.exit === 'proxy'}
				<p class="text-[13px] text-fg-muted" data-route-address>{t('routeAnyTarget')}</p>
			{:else}
				<p class="font-mono text-[13px] [overflow-wrap:anywhere]" data-route-address>
					{target}
				</p>
			{/if}
			{#if rule.forward.virtual}
				<VirtualPeers side="forward" channel={rule.forward.virtual} {rules} self={rule.name} />
			{/if}
		</div>
	</li>
</ol>
