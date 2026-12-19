<script lang="ts">
	import { tick, type Snippet } from 'svelte';
	import IconPlus from '~icons/lucide/plus';
	import IconWand from '~icons/lucide/wand-sparkles';
	import IconX from '~icons/lucide/x';
	import { redactCredentials } from '../../format';
	import { t, type MessageKey } from '../../i18n.svelte';
	import { list } from '../../list';
	import { nodeIndex } from '../../nodeIndex.svelte';
	import { isNodeName, nodeURLs } from '../../nodes';
	import { newUrl, type DraftErrors, type HopDraft, type UrlDraft } from '../../ruleEditor';
	import Button from '../ui/Button.svelte';
	import IconButton from '../ui/IconButton.svelte';

	// One hop of a way as it is edited: the URLs of the servers that balance it, each typed or put
	// together in the URL builder.
	interface Props {
		hop: HopDraft;
		// Per-URL errors are read from `urls`, keyed by UrlDraft.id, and cleared as the row is edited.
		errors: DraftErrors;
		// Names the controls: those of the hop are <idPrefix>-hop-<id>…, its URLs <idPrefix>-url-<id>.
		idPrefix: string;
		title: string;
		// Opens the URL builder for the current text; resolves with the chosen URL or null.
		build: (current: string) => Promise<string | null>;
		// What is done with the hop as one of its way: moved, taken out.
		actions: Snippet;
		// What says more of the hop under its title.
		note?: string;
	}

	let {
		hop = $bindable(),
		errors = $bindable(),
		idPrefix,
		title,
		build,
		actions,
		note = ''
	}: Props = $props();

	const hopId = $derived(`${idPrefix}-hop-${hop.id}`);
	// The nodes the URLs can name, offered as the URL is typed.
	const nodesId = $derived(`${hopId}-nodes`);
	const nodeChoices = $derived([...nodeIndex.known.values()]);
	const nodeNote = (node: (typeof nodeChoices)[number]): string =>
		node.url
			? redactCredentials(node.url)
			: t('nodes.hopGroup', { nodes: list(node.nodes).join(', ') });
	// What a row that names a node stands for: its URL, or the nodes of its group; a name no node has
	// is told as such, and the server refuses it.
	function resolution(value: string): { text: string; unknown: boolean } | null {
		const entry = value.trim();
		if (!isNodeName(entry)) return null;
		const node = nodeIndex.known.get(entry);
		if (!node) return { text: t('nodes.hopUnknown'), unknown: true };
		if (node.url)
			return { text: t('nodes.hopNode', { url: redactCredentials(node.url) }), unknown: false };
		const urls = nodeURLs(entry, nodeIndex.known).map(redactCredentials);
		return {
			text:
				t('nodes.hopGroup', { nodes: list(node.nodes).join(', ') }) +
				(urls.length ? ' · ' + urls.join(', ') : ''),
			unknown: false
		};
	}
	const urlId = (url: UrlDraft) => `${idPrefix}-url-${url.id}`;
	const errorOf = (url: UrlDraft): MessageKey | undefined => errors.urls?.[url.id];
	const clearError = (url: UrlDraft) => {
		if (errors.urls) delete errors.urls[url.id];
	};

	async function focus(id: string) {
		await tick();
		document.getElementById(id)?.focus();
	}

	function addUrl() {
		const url = newUrl();
		hop.urls.push(url);
		void focus(urlId(url));
	}

	function removeUrl(index: number) {
		hop.urls.splice(index, 1);
		const next = hop.urls[Math.min(index, hop.urls.length - 1)];
		void focus(next ? urlId(next) : `${hopId}-add-url`);
	}

	async function openBuilder(url: UrlDraft) {
		const result = await build(url.value);
		if (result === null) return;
		url.value = result;
		clearError(url);
		void focus(urlId(url));
	}
</script>

<div class="flex flex-wrap items-center justify-between gap-2">
	<h4 id="{hopId}-title" class="text-sm font-medium">{title}</h4>
	<div class="flex items-center gap-0.5">
		{@render actions()}
	</div>
</div>
{#if note}
	<p class="text-xs text-fg-muted" data-hop-note>{note}</p>
{/if}
<div class="mt-2 space-y-2">
	{#each hop.urls as url, position (url.id)}
		{@const error = errorOf(url)}
		{@const named = error ? null : resolution(url.value)}
		<div>
			<div class="flex items-center gap-1.5">
				<label for={urlId(url)} class="sr-only">
					{t('proxyURL')}
					{t('urlNumber', { number: position + 1 })}
				</label>
				<input
					id={urlId(url)}
					class="input font-mono text-[13px]"
					type="text"
					bind:value={url.value}
					oninput={() => clearError(url)}
					placeholder={t('nodes.hopPlaceholder')}
					list={nodesId}
					aria-invalid={error ? true : undefined}
					aria-describedby={error
						? `${urlId(url)}-error`
						: named
							? `${urlId(url)}-node`
							: undefined}
					spellcheck="false"
					autocomplete="off"
					autocapitalize="none"
				/>
				<IconButton label={t('build')} onclick={() => void openBuilder(url)}>
					<IconWand class="size-4" aria-hidden="true" />
				</IconButton>
				<IconButton label={t('remove')} onclick={() => removeUrl(position)}>
					<IconX class="size-4" aria-hidden="true" />
				</IconButton>
			</div>
			{#if error}
				<p id="{urlId(url)}-error" class="mt-1 text-xs text-danger">{t(error)}</p>
			{:else if named}
				<p
					id="{urlId(url)}-node"
					class="mt-1 truncate text-xs {named.unknown ? 'text-warning' : 'text-fg-muted'}"
					data-hop-node={named.unknown ? 'unknown' : 'known'}
				>
					{named.text}
				</p>
			{/if}
		</div>
	{/each}
	<datalist id={nodesId}>
		{#each nodeChoices as node (node.name)}
			<option value={node.name}>{nodeNote(node)}</option>
		{/each}
	</datalist>
	<Button id="{hopId}-add-url" variant="ghost" onclick={addUrl}>
		<IconPlus class="size-4" aria-hidden="true" />
		{t('addURL')}
	</Button>
</div>
