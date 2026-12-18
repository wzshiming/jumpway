<script lang="ts">
	import { tick, type Snippet } from 'svelte';
	import IconPlus from '~icons/lucide/plus';
	import IconWand from '~icons/lucide/wand-sparkles';
	import IconX from '~icons/lucide/x';
	import { t, type MessageKey } from '../../i18n.svelte';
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
					placeholder="socks5://user:pass@host:1080"
					aria-invalid={error ? true : undefined}
					aria-describedby={error ? `${urlId(url)}-error` : undefined}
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
			{/if}
		</div>
	{/each}
	<Button id="{hopId}-add-url" variant="ghost" onclick={addUrl}>
		<IconPlus class="size-4" aria-hidden="true" />
		{t('addURL')}
	</Button>
</div>
