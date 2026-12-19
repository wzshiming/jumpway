<script lang="ts">
	import HelpTip from '../../lib/components/ui/HelpTip.svelte';
	import ConnectionPath from '../../lib/components/inspect/ConnectionPath.svelte';
	import type { RuleConnection } from '../../lib/connections';
	import Time from '../../lib/components/ui/Time.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { routeName } from '../../lib/routeStats';
	import { statsRoute } from '../../lib/routes';

	// The item shows the connection's traffic, client, process and duration; this adds the two
	// verbose facts it leaves out.
	let { connection }: { connection: RuleConnection } = $props();
</script>

<dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-[13px]" data-connection-facts>
	<dt class="text-fg-subtle">{t('started')}</dt>
	<dd class="font-mono text-fg tabular-nums" data-started>
		<Time value={connection.started} />
	</dd>
	<dt class="flex items-center gap-1 text-fg-subtle">
		{t('path')}
		<HelpTip concept={t('path')} text={t('help.path')} />
	</dt>
	<dd class="min-w-0 leading-5 text-fg" data-path>
		<ConnectionPath path={connection.path} target={connection.target} />
	</dd>
	{#if connection.route}
		<dt class="text-fg-subtle">{t('routeTaken')}</dt>
		<dd class="min-w-0 text-fg" data-route-taken>
			<a
				href={statsRoute('connections', connection.rule, connection.route)}
				class="text-link hover:underline"
			>
				{routeName(connection.route)}
			</a>
		</dd>
	{/if}
</dl>
