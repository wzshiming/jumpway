<script lang="ts">
	import { tooltip } from '../../lib/actions/tooltip.svelte';
	import Disclosure from '../../lib/components/stats/Disclosure.svelte';
	import NetworkBadge from '../../lib/components/stats/NetworkBadge.svelte';
	import Address from '../../lib/components/inspect/Address.svelte';
	import RuleRef from '../../lib/components/inspect/RuleRef.svelte';
	import { DASH, formatCount } from '../../lib/format';
	import { around, t } from '../../lib/i18n.svelte';
	import {
		ROUTE_CLASSES,
		ROUTE_HELP,
		ROUTE_LABELS,
		binaryName,
		processRoutes
	} from '../../lib/processes';
	import { list } from '../../lib/list';
	import type { ProcessEntry } from '../../lib/types';

	// One process: its identity and how many of its sockets take each route stay visible; the
	// expansion lists every socket.
	interface Props {
		process: ProcessEntry;
		expanded: boolean;
		ontoggle: (pid: number) => void;
	}

	let { process, expanded, ontoggle }: Props = $props();

	const name = $derived(process.name || DASH);
	const routes = $derived(processRoutes(process));
	const sockets = $derived(list(process.sockets));
	// The binary's name, unless it only repeats the process name above it.
	const binary = $derived.by(() => {
		const name = process.exe ? binaryName(process.exe) : '';
		return name === process.name ? '' : name;
	});
</script>

<Disclosure
	prefix="process-details"
	name={name + ' (' + process.pid + ')'}
	key={String(process.pid)}
	open={expanded}
	ontoggle={() => ontoggle(process.pid)}
	data-process={process.pid}
>
	{#snippet identity()}
		<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
			<span
				class="line-clamp-2 min-w-0 font-mono text-[15px] font-semibold [overflow-wrap:anywhere] text-fg"
				title={name}
				data-process-name
			>
				{name}
			</span>
			<span class="text-xs text-fg-muted tabular-nums" data-pid>{process.pid}</span>
			{#if process.self}
				<span
					class="rounded-md bg-accent-soft px-1.5 py-0.5 text-xs font-medium text-accent-strong"
					data-self
				>
					{t('jumpwayProcess')}
				</span>
			{/if}
		</div>
	{/snippet}
	{#snippet detail()}
		<div class="min-w-0 text-xs text-fg-muted">
			{#if binary}
				<!-- The binary's name only; its full path is in the expanded details. -->
				<p class="truncate font-mono text-[13px]" data-exe>{binary}</p>
			{/if}
			{#if process.user}
				<p data-user>{t('user')}: <span class="text-fg">{process.user}</span></p>
			{/if}
		</div>
	{/snippet}
	{#snippet stats()}
		<ul class="flex flex-wrap items-center gap-1.5 text-xs" data-route-counts>
			{#each routes as route (route)}
				<li>
					<span
						class="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 font-medium {ROUTE_CLASSES[
							route
						]}"
						data-route-count={route}
						use:tooltip={t(ROUTE_HELP[route])}
					>
						{t(ROUTE_LABELS[route])}
						<span class="tabular-nums">{formatCount(process.counts[route])}</span>
					</span>
				</li>
			{:else}
				<li class="text-fg-muted">{t('noSockets')}</li>
			{/each}
		</ul>
	{/snippet}
	{#if process.exe}
		<dl class="mb-3 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 text-[13px]" data-process-facts>
			<dt class="text-fg-subtle">{t('executable')}</dt>
			<dd class="font-mono [overflow-wrap:anywhere] text-fg" data-exe-full>{process.exe}</dd>
		</dl>
	{/if}
	<ul class="divide-y divide-line" data-sockets>
		{#each sockets as socket, index (index)}
			<li
				class="grid grid-cols-[auto_minmax(0,1fr)] items-baseline gap-x-3 gap-y-1 py-2 text-[13px] first:pt-0 last:pb-0 @2xl:grid-cols-[8rem_9.5rem_minmax(0,1.2fr)_minmax(0,1fr)]"
				data-socket={socket.route}
			>
				<span>
					<span
						class="inline-block rounded-md px-1.5 py-0.5 text-xs font-medium whitespace-nowrap {ROUTE_CLASSES[
							socket.route
						]}"
						use:tooltip={t(ROUTE_HELP[socket.route])}
					>
						{t(ROUTE_LABELS[socket.route])}
					</span>
				</span>
				<span
					class="flex flex-wrap items-center gap-1 text-xs text-fg-muted @max-2xl:col-start-2 @max-2xl:row-start-1"
					data-socket-protocol
				>
					<NetworkBadge network={socket.proto} />
					{#if socket.family === 6}<span>IPv6</span>{/if}
					{#if socket.state}<span>{socket.state}</span>{/if}
				</span>
				<span
					class="col-span-2 font-mono [overflow-wrap:anywhere] text-fg @2xl:col-span-1"
					data-socket-addresses
				>
					<Address address={socket.local} />{#if socket.remote}{' '}<span
							class="inline-flex max-w-full min-w-0 items-center gap-1"
							><span class="text-fg-subtle">{'\u2192'}</span>{' '}<Address
								address={socket.remote}
							/></span
						>{/if}
				</span>
				<span class="col-span-2 min-w-0 @2xl:col-span-1">
					{#if socket.connection}
						{@const [before, after] = around('viaRule', 'rule')}
						<span class="inline-flex max-w-full min-w-0 flex-wrap items-baseline gap-x-1.5">
							<span class="text-xs text-fg-muted" data-socket-rule
								>{before}<RuleRef name={socket.connection.rule} />{after}</span
							>
							<Address
								address={socket.connection.target}
								class="text-fg-muted"
								data-socket-target
							/>
						</span>
					{/if}
				</span>
			</li>
		{/each}
	</ul>
</Disclosure>
