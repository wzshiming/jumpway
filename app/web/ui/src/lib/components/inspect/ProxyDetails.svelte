<script lang="ts">
	import { redactURL } from '../../format';
	import { t } from '../../i18n.svelte';
	import { operatorOf } from '../../geo';
	import { geo } from '../../geo.svelte';
	import Address from './Address.svelte';

	// A proxy hop: its role in the chain, and for each of its proxies the protocol, server and
	// where that server is.
	interface Props {
		title: string;
		urls: readonly string[];
	}

	let { title, urls }: Props = $props();

	interface Server {
		url: string;
		scheme: string;
		server: string;
	}

	const servers = $derived(
		urls.map((url): Server => {
			try {
				const parsed = new URL(url);
				const scheme = parsed.protocol.replace(/:$/, '');
				return { url, scheme, server: parsed.host };
			} catch {
				return { url, scheme: '', server: '' };
			}
		})
	);
</script>

<header class="pr-7">
	<p class="text-xs text-fg-subtle">{t('inspect.proxy')}</p>
	<p class="mt-0.5 font-semibold [overflow-wrap:anywhere]" data-inspect-value>{title}</p>
</header>

<ul class="mt-2 space-y-2" data-inspect-servers>
	{#each servers as server, index (index)}
		<li class="min-w-0" data-inspect-server>
			{#if server.server}
				{@const operator = operatorOf(geo.of(server.server))}
				<span
					class="rounded bg-surface-2 px-1 py-px font-mono text-[11px] text-fg-muted uppercase"
					data-inspect-scheme>{server.scheme}</span
				>{' '}<Address address={server.server} interactive={false} data-inspect-host />
				{#if operator}
					<span class="block text-xs [overflow-wrap:anywhere] text-fg-muted">{operator}</span>
				{/if}
			{:else}
				<span class="font-mono [overflow-wrap:anywhere]">{redactURL(server.url)}</span>
			{/if}
		</li>
	{/each}
</ul>
{#if urls.length > 1}
	<p class="mt-2 text-xs text-fg-muted">{t('inspect.balanced')}</p>
{/if}
