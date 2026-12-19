<script lang="ts">
	import { tick } from 'svelte';
	import IconChevronDown from '~icons/lucide/chevron-down';
	import IconChevronUp from '~icons/lucide/chevron-up';
	import IconPlus from '~icons/lucide/plus';
	import IconWand from '~icons/lucide/wand-sparkles';
	import IconX from '~icons/lucide/x';
	import { redactCredentials } from '../../format';
	import { t, type MessageKey } from '../../i18n.svelte';
	import { list } from '../../list';
	import { isNodeName, isURLEntry, nodeURLs } from '../../nodes';
	import type { ProxyNode } from '../../types';
	import { newUrl, type UrlDraft } from '../../wayDraft';
	import Button from '../ui/Button.svelte';
	import IconButton from '../ui/IconButton.svelte';

	// The entries a hop of a way balances, or a node stands for, as they are edited alike: each row a
	// proxy URL, typed or put together in the URL builder, or the name of a node, chosen from the
	// list its button opens or offered as it is typed, and told what it stands for.
	interface Props {
		urls: UrlDraft[];
		// The errors of the rows, by UrlDraft.id.
		errors?: Record<number, MessageKey>;
		// Clears the error of a row, as it is edited or taken out.
		onclear: (id: number) => void;
		// Names the controls: the rows are <idPrefix>-url-<id>, the add button <addId> and the nodes
		// offered <addId>-nodes.
		idPrefix: string;
		addId: string;
		// The nodes a row can name, by name, which tell what it stands for.
		known: ReadonlyMap<string, ProxyNode>;
		// The nodes offered as a row is typed; all those known by default.
		choices?: readonly ProxyNode[];
		// Opens the URL builder for the current text; resolves with the chosen URL or null.
		build: (current: string) => Promise<string | null>;
		// Called once a row is edited, added or taken out.
		onchange?: () => void;
	}

	let {
		urls = $bindable(),
		errors,
		onclear,
		idPrefix,
		addId,
		known,
		choices,
		build,
		onchange
	}: Props = $props();

	const listId = $derived(`${addId}-nodes`);
	const offered = $derived(choices ?? [...known.values()]);
	const nodeNote = (node: ProxyNode): string =>
		list(node.entries)
			.map((entry) => (isURLEntry(entry) ? redactCredentials(entry) : entry))
			.join(', ');
	// What a row that names a node stands for: the URLs it goes through; a name no node has is told
	// as such, and is refused.
	function resolution(value: string): { text: string; unknown: boolean } | null {
		const entry = value.trim();
		if (!isNodeName(entry)) return null;
		if (!known.has(entry)) return { text: t('nodes.hopUnknown'), unknown: true };
		const resolved = nodeURLs(entry, known).map(redactCredentials);
		return { text: t('nodes.hopNode', { urls: resolved.join(', ') }), unknown: false };
	}
	const urlId = (url: UrlDraft) => `${idPrefix}-url-${url.id}`;
	const errorOf = (url: UrlDraft): MessageKey | undefined => errors?.[url.id];
	function edited(url: UrlDraft) {
		onclear(url.id);
		onchange?.();
	}

	async function focus(id: string) {
		await tick();
		document.getElementById(id)?.focus();
	}

	function add() {
		const url = newUrl();
		urls.push(url);
		onchange?.();
		void focus(urlId(url));
	}

	function remove(index: number) {
		const [url] = urls.splice(index, 1);
		onclear(url.id);
		onchange?.();
		const next = urls[Math.min(index, urls.length - 1)];
		void focus(next ? urlId(next) : addId);
	}

	// The row whose list of nodes is open, by UrlDraft.id; one at a time.
	let picking = $state<number | null>(null);
	const pickId = (url: UrlDraft) => `${urlId(url)}-pick`;

	function togglePick(url: UrlDraft) {
		picking = picking === url.id ? null : url.id;
		if (picking !== null) void focus(`${pickId(url)}-0`);
	}

	function closePick(url: UrlDraft) {
		picking = null;
		void focus(pickId(url));
	}

	function pick(url: UrlDraft, name: string) {
		url.value = name;
		edited(url);
		picking = null;
		void focus(urlId(url));
	}

	// Up and down move along the nodes, Home and End to either end, and Escape closes the list.
	function onPickKey(event: KeyboardEvent, url: UrlDraft, index: number) {
		const last = offered.length - 1;
		const to =
			event.key === 'ArrowDown'
				? Math.min(index + 1, last)
				: event.key === 'ArrowUp'
					? Math.max(index - 1, 0)
					: event.key === 'Home'
						? 0
						: event.key === 'End'
							? last
							: null;
		if (to !== null) {
			event.preventDefault();
			document.getElementById(`${pickId(url)}-${to}`)?.focus();
		} else if (event.key === 'Escape') {
			event.preventDefault();
			event.stopPropagation();
			closePick(url);
		}
	}

	async function openBuilder(url: UrlDraft) {
		const result = await build(url.value);
		if (result === null) return;
		url.value = result;
		edited(url);
		void focus(urlId(url));
	}
</script>

<div class="space-y-2" data-proxy-entries>
	{#each urls as url, position (url.id)}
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
					oninput={() => edited(url)}
					placeholder={t('nodes.hopPlaceholder')}
					list={listId}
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
				<IconButton
					id={pickId(url)}
					label={t('nodes.hopPick')}
					haspopup="listbox"
					expanded={picking === url.id}
					controls="{pickId(url)}-list"
					onclick={() => togglePick(url)}
				>
					{#if picking === url.id}
						<IconChevronUp class="size-4" aria-hidden="true" />
					{:else}
						<IconChevronDown class="size-4" aria-hidden="true" />
					{/if}
				</IconButton>
				<IconButton label={t('build')} onclick={() => void openBuilder(url)}>
					<IconWand class="size-4" aria-hidden="true" />
				</IconButton>
				<IconButton label={t('remove')} onclick={() => remove(position)}>
					<IconX class="size-4" aria-hidden="true" />
				</IconButton>
			</div>
			{#if picking === url.id}
				<div
					id="{pickId(url)}-list"
					class="mt-1.5 rounded-md border border-line bg-surface p-1"
					data-node-pick
				>
					{#if offered.length}
						<ul class="max-h-56 overflow-y-auto" role="listbox" aria-label={t('nodes.hopPick')}>
							{#each offered as node, index (node.name)}
								{@const chosen = url.value.trim() === node.name}
								<li role="none">
									<button
										id="{pickId(url)}-{index}"
										type="button"
										role="option"
										aria-selected={chosen}
										class="flex w-full min-w-0 items-center gap-2 rounded px-1.5 py-1 text-left text-[13px] hover:bg-surface-2 focus:bg-surface-2 focus:outline-none {chosen
											? 'text-accent'
											: ''}"
										onclick={() => pick(url, node.name)}
										onkeydown={(event) => onPickKey(event, url, index)}
									>
										<span class="shrink-0 font-mono">{node.name}</span>
										<span class="min-w-0 truncate font-mono text-xs text-fg-muted"
											>{nodeNote(node)}</span
										>
									</button>
								</li>
							{/each}
						</ul>
					{:else}
						<p class="px-1.5 py-1 text-xs text-fg-muted" data-node-pick-none>
							{t('nodes.hopPickNone')}
						</p>
					{/if}
				</div>
			{/if}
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
	<datalist id={listId}>
		{#each offered as node (node.name)}
			<option value={node.name}>{nodeNote(node)}</option>
		{/each}
	</datalist>
	<Button id={addId} variant="ghost" onclick={add}>
		<IconPlus class="size-4" aria-hidden="true" />
		{t('addURL')}
	</Button>
</div>
