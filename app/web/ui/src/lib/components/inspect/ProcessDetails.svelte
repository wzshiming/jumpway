<script lang="ts">
	import { onMount } from 'svelte';
	import { formatCount } from '../../format';
	import { t } from '../../i18n.svelte';
	import { processRoutes, ROUTE_CLASSES, ROUTE_LABELS } from '../../processes';
	import { processes } from '../../processes.svelte';
	import { list } from '../../types';

	// A local process: its executable, user and how its sockets are routed.
	interface Props {
		pid: number;
		name: string;
	}

	let { pid, name }: Props = $props();

	// The process list is polled only while someone looks at it.
	onMount(() => processes.subscribe());

	const entry = $derived(list(processes.data?.processes).find((item) => item.pid === pid) ?? null);
	const routes = $derived(entry ? processRoutes(entry) : []);
</script>

<header class="pr-7">
	<p class="text-xs text-fg-subtle">{t('inspect.process')}</p>
	<p class="mt-0.5 font-mono font-semibold [overflow-wrap:anywhere]" data-inspect-value>
		{entry?.name || name}
	</p>
</header>

<dl class="mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1.5">
	<dt class="text-fg-subtle">{t('inspect.pid')}</dt>
	<dd class="min-w-0 tabular-nums" data-inspect-pid>{pid}</dd>
	{#if entry?.exe}
		<dt class="text-fg-subtle">{t('executable')}</dt>
		<dd class="min-w-0 font-mono [overflow-wrap:anywhere]" data-inspect-exe>{entry.exe}</dd>
	{/if}
	{#if entry?.user}
		<dt class="text-fg-subtle">{t('user')}</dt>
		<dd class="min-w-0 [overflow-wrap:anywhere]">{entry.user}</dd>
	{/if}
	{#if routes.length}
		<dt class="text-fg-subtle">{t('inspect.sockets')}</dt>
		<dd class="flex min-w-0 flex-wrap gap-1" data-inspect-routes>
			{#each routes as route (route)}
				<span class="rounded-md px-1.5 py-0.5 text-xs font-medium {ROUTE_CLASSES[route]}">
					{t(ROUTE_LABELS[route])}
					<span class="tabular-nums">{formatCount(entry?.counts[route])}</span>
				</span>
			{/each}
		</dd>
	{/if}
</dl>
{#if processes.data && !entry}
	<p class="mt-2 text-fg-muted">{t('inspect.processGone')}</p>
{/if}

<nav class="mt-3 border-t border-line pt-2 text-xs">
	<a href="#/processes" class="text-accent hover:underline">{t('inspect.viewProcesses')}</a>
</nav>
