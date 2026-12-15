<script lang="ts">
	import IconRoute from '~icons/lucide/route';
	import IconUnplug from '~icons/lucide/unplug';
	import { inspect } from '../../lib/actions/inspect.svelte';
	import Disclosure from '../../lib/components/stats/Disclosure.svelte';
	import NetworkBadge from '../../lib/components/stats/NetworkBadge.svelte';
	import TrafficMetrics from '../../lib/components/stats/TrafficMetrics.svelte';
	import Address from '../../lib/components/inspect/Address.svelte';
	import ProcessRef from '../../lib/components/inspect/ProcessRef.svelte';
	import RuleRef from '../../lib/components/inspect/RuleRef.svelte';
	import IconButton from '../../lib/components/ui/IconButton.svelte';
	import Time from '../../lib/components/ui/Time.svelte';
	import type { RuleConnection } from '../../lib/connections';
	import { list } from '../../lib/types';
	import { DASH } from '../../lib/format';
	import { t } from '../../lib/i18n.svelte';
	import { trend } from '../../lib/trend.svelte';
	import ConnectionDetails from './ConnectionDetails.svelte';

	// One connection as the same kind of item as a rule or a host: everything the snapshot knows
	// about it stays visible; the expansion adds only the start time and the verbose path.
	interface Props {
		connection: RuleConnection;
		expanded: boolean;
		pending: boolean;
		ontoggle: (id: number) => void;
		ondisconnect: (id: number) => void;
	}

	let { connection, expanded, pending, ontoggle, ondisconnect }: Props = $props();

	const name = $derived(connection.target || DASH);
</script>

<Disclosure
	prefix="connection-details"
	{name}
	key={String(connection.id)}
	open={expanded}
	ontoggle={() => ontoggle(connection.id)}
	data-connection={connection.id}
>
	{#snippet identity()}
		<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
			<NetworkBadge network={connection.network} />
			<Address
				address={connection.target}
				label={name}
				class="text-[15px] font-semibold text-fg"
				data-target
			/>
			{#if connection.host}
				<Address address={connection.host} class="text-[13px] text-fg-muted" data-host />
			{/if}
			<RuleRef name={connection.rule} data-rule-link />
			<button
				type="button"
				class="icon-btn relative z-10 size-6"
				aria-label={t('path')}
				data-path-button
				use:inspect={{ kind: 'path', path: list(connection.path), target: connection.target }}
			>
				<IconRoute class="size-3.5" aria-hidden="true" />
			</button>
		</div>
	{/snippet}
	{#snippet detail()}
		<span class="inline-flex max-w-full min-w-0 flex-wrap items-baseline gap-x-1.5" data-client>
			<Address address={connection.client} label={connection.client || DASH} class="text-[13px]" />
			{#if connection.process}
				<ProcessRef
					pid={connection.process.pid}
					name={connection.process.name}
					class="text-xs text-fg-muted"
					data-process-link
				/>
			{/if}
		</span>
	{/snippet}
	{#snippet summary()}
		<div class="flex items-center justify-between gap-2 @3xl:justify-end">
			<Time
				value={connection.started}
				mode="duration"
				class="text-[13px] whitespace-nowrap text-fg-muted tabular-nums"
				data-duration
			/>
			<span class="relative z-10">
				<IconButton
					label={t('disconnect')}
					disabled={pending}
					onclick={() => ondisconnect(connection.id)}
				>
					<IconUnplug class="size-4" aria-hidden="true" />
				</IconButton>
			</span>
		</div>
	{/snippet}
	{#snippet stats()}
		<TrafficMetrics stats={connection.stats} trend={trend.ofConnection(connection.id)} />
	{/snippet}
	<ConnectionDetails {connection} />
</Disclosure>
