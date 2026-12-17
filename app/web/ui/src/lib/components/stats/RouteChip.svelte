<script module lang="ts">
	import type { MessageKey } from '../../i18n.svelte';
	import type { SocketRoute } from '../../types';

	// Text and background per route: going through JumpWay reads as healthy, bypassing it as a warning.
	const CLASSES: Record<SocketRoute, string> = {
		proxied: 'bg-running-soft text-running',
		jumpway: 'bg-running-soft text-running',
		direct: 'bg-warning-soft text-warning',
		local: 'bg-surface-2 text-fg-muted',
		listen: 'bg-surface-2 text-fg-muted',
		self: 'bg-surface-2 text-fg-subtle'
	};

	const HELP: Record<SocketRoute, MessageKey> = {
		proxied: 'help.socketRoute.proxied',
		jumpway: 'help.socketRoute.jumpway',
		direct: 'help.socketRoute.direct',
		local: 'help.socketRoute.local',
		listen: 'help.socketRoute.listen',
		self: 'help.socketRoute.self'
	};
</script>

<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { tooltip } from '../../actions/tooltip.svelte';
	import { formatCount } from '../../format';
	import { t } from '../../i18n.svelte';
	import { ROUTE_LABELS } from '../../processes';

	// The route a process's sockets take, and how many take it when `count` is given. Hovering
	// explains the route, except where `explain` is false: inside a detail card.
	interface Props extends HTMLAttributes<HTMLSpanElement> {
		route: SocketRoute;
		count?: number;
		explain?: boolean;
	}

	let { route, count, explain = true, ...rest }: Props = $props();
</script>

<span
	class="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-xs font-medium whitespace-nowrap {CLASSES[
		route
	]}"
	use:tooltip={explain ? t(HELP[route]) : null}
	{...rest}
>
	{t(ROUTE_LABELS[route])}
	{#if count !== undefined}
		<span class="tabular-nums">{formatCount(count)}</span>
	{/if}
</span>
