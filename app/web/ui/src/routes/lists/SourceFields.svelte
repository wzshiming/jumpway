<script lang="ts">
	import IconLoader from '~icons/lucide/loader-circle';
	import IconTrash from '~icons/lucide/trash-2';
	import Field from '../../lib/components/ui/Field.svelte';
	import HelpTip from '../../lib/components/ui/HelpTip.svelte';
	import IconButton from '../../lib/components/ui/IconButton.svelte';
	import Time from '../../lib/components/ui/Time.svelte';
	import { around, t, tOr, type MessageKey } from '../../lib/i18n.svelte';
	import {
		formatChoices,
		formatsOfOption,
		isAutoFormat,
		LIST_INTERVALS,
		optionsOf,
		SOURCE_KINDS,
		sourceState,
		type SourceDraft
	} from '../../lib/listsSettings';
	import type { Routing, SourceStatus } from '../../lib/types';

	// One file or URL of a list, or one hosts file of a DNS: where it is read from, the format it is
	// written in, unless it is a hosts file, how often a URL is downloaded again and through which
	// rule, and how its last read went.
	interface Props {
		source: SourceDraft;
		// Its place, from 0, which names it.
		index: number;
		// The prefix of the ids of its fields, unique on the page.
		idPrefix: string;
		// The formats and their options, as the server has them; null for a hosts file, which has none.
		routing: Routing | null;
		// The proxy rules a URL can download through.
		proxyRules: string[];
		// Why its file or URL does not read.
		error?: MessageKey | null;
		// How it ran when it was saved where it is; undefined for one added here.
		status?: SourceStatus;
		// The entries the count of its state tells of: 'lists.count' or the domains of a hosts file.
		countKey?: MessageKey;
		onclear: () => void;
		onremove: () => void;
	}

	let {
		source,
		index,
		idPrefix,
		routing,
		proxyRules,
		error = null,
		status,
		countKey = 'lists.count',
		onclear,
		onremove
	}: Props = $props();

	const id = (field: string) => `${idPrefix}-${field}`;
	const number = $derived(index + 1);
	const options = $derived(routing ? optionsOf(routing, source.format) : []);
	const state = $derived(status ? sourceState(status) : null);

	const intervalLabel = (value: string): string =>
		value === '' ? t('lists.interval.') : tOr('interval.' + value, value);
	// A saved interval outside the offered ones stays selectable.
	const intervals = $derived(
		(LIST_INTERVALS as readonly string[]).includes(source.interval)
			? [...LIST_INTERVALS]
			: [...LIST_INTERVALS, source.interval]
	);
	// A saved rule that is no proxy rule now stays selectable, so it is not silently replaced.
	const downloadRules = $derived(
		source.downloadRule && !proxyRules.includes(source.downloadRule)
			? [source.downloadRule, ...proxyRules]
			: proxyRules
	);
	const formatLabel = (name: string): string => tOr('lists.format.' + name, name);
	// An option of auto-detection is labelled as a format that defines it.
	function optionText(prefix: 'option' | 'optionHint', option: string): string | null {
		for (const format of formatsOfOption(routing, source.format, option)) {
			const text = tOr(`lists.${prefix}.${format}.${option}`, '');
			if (text) return text;
		}
		return null;
	}
</script>

<li
	class="rounded-md border border-line bg-surface-2 p-3"
	aria-labelledby={id('title')}
	data-source={index}
>
	<div class="flex items-center gap-2">
		<h4 id={id('title')} class="text-xs font-medium text-fg-muted">
			{t('lists.sourceTitle', { number })}
		</h4>
		<div class="segment ml-2" role="radiogroup" aria-label={t('lists.source')}>
			{#each SOURCE_KINDS as kind (kind)}
				<label>
					<input
						type="radio"
						name={id('kind')}
						value={kind}
						bind:group={source.kind}
						onchange={onclear}
					/>
					{t(`lists.source.${kind}`)}
				</label>
			{/each}
		</div>
		<div class="ml-auto">
			<IconButton label={t('lists.removeSource', { number })} onclick={onremove}>
				<IconTrash class="size-4" aria-hidden="true" />
			</IconButton>
		</div>
	</div>

	{#if status && state}
		<div class="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs" data-source-state={state}>
			{#if state === 'loading'}
				<span class="inline-flex items-center gap-1 text-fg-muted" role="status">
					<IconLoader class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
					{t('lists.state.loading')}
				</span>
			{:else if state === 'waiting'}
				<span class="text-fg-muted">{t('lists.state.waiting')}</span>
			{/if}
			{#if status.updated}
				<span class="text-fg-muted" data-source-count>{t(countKey, { count: status.entries })}</span
				>
				<!-- The format the content told, of a source that names none: until the server saves it. -->
				{#if routing && status.format && isAutoFormat(source.format, routing)}
					<span class="text-fg-muted" data-source-format>
						{t('lists.detected', { format: formatLabel(status.format) })}
					</span>
				{/if}
			{/if}
			{#if status.ignored}
				<span class="inline-flex items-center gap-1 text-fg-muted" data-source-ignored>
					{t('lists.ignored', { count: status.ignored })}
					<HelpTip
						concept={t('lists.ignored', { count: status.ignored })}
						text={t('lists.ignoredHint')}
					/>
				</span>
			{/if}
			{#if status.skipped}
				<span class="text-warning" data-source-skipped>
					{t('lists.skipped', { count: status.skipped })}
				</span>
			{/if}
			{#if status.updated}
				{@const [before, after] = around('lists.updated', 'time')}
				<span class="text-fg-muted">
					{before}<Time value={status.updated} mode="ago" />{after}
				</span>
			{/if}
			{#if status.error}
				<p class="basis-full [overflow-wrap:anywhere] text-danger" role="status" data-source-error>
					{t('lists.state.failed', { error: status.error })}
				</p>
			{/if}
		</div>
	{/if}

	<div class="mt-3 grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
		{#if source.kind === 'file'}
			<Field
				id={id('file')}
				label={t('lists.file')}
				hint={t('lists.fileHint')}
				error={error ? t(error) : null}
			>
				{#snippet children({ describedBy, invalid })}
					<input
						id={id('file')}
						class="input font-mono text-[13px]"
						type="text"
						bind:value={source.file}
						oninput={onclear}
						placeholder={routing ? './lists/mine.txt' : './hosts'}
						aria-invalid={invalid || undefined}
						aria-describedby={describedBy}
						spellcheck="false"
						autocapitalize="none"
					/>
				{/snippet}
			</Field>
		{:else}
			<Field
				id={id('url')}
				label={t('lists.url')}
				hint={routing ? t('lists.urlHint') : null}
				error={error ? t(error) : null}
			>
				{#snippet children({ describedBy, invalid })}
					<input
						id={id('url')}
						class="input font-mono text-[13px]"
						type="url"
						bind:value={source.url}
						oninput={onclear}
						placeholder={routing ? 'https://example.com/list.txt' : 'https://example.com/hosts'}
						aria-invalid={invalid || undefined}
						aria-describedby={describedBy}
						spellcheck="false"
						autocapitalize="none"
					/>
				{/snippet}
			</Field>
		{/if}
		{#if routing}
			<Field id={id('format')} label={t('lists.format')} hint={t('lists.formatHint')}>
				{#snippet children({ describedBy })}
					<select
						id={id('format')}
						class="input"
						bind:value={
							() => source.format || routing.default_format,
							(value) => (source.format = value === routing.default_format ? '' : value)
						}
						aria-describedby={describedBy}
					>
						{#each formatChoices(routing, source.format) as format (format.name)}
							<option value={format.name}>{formatLabel(format.name)}</option>
						{/each}
					</select>
				{/snippet}
			</Field>
			{#each options as option (option)}
				<Field
					id={id('option-' + option)}
					label={optionText('option', option) ?? option}
					hint={optionText('optionHint', option) ?? t('lists.optionHint')}
					optional
				>
					{#snippet children({ describedBy })}
						<input
							id={id('option-' + option)}
							class="input font-mono text-[13px]"
							type="text"
							bind:value={
								() => source.options[option] ?? '', (value) => (source.options[option] = value)
							}
							aria-describedby={describedBy}
							spellcheck="false"
							autocapitalize="none"
						/>
					{/snippet}
				</Field>
			{/each}
		{/if}
		{#if source.kind === 'url'}
			<Field id={id('interval')} label={t('lists.interval')}>
				{#snippet children({ describedBy })}
					<select
						id={id('interval')}
						class="input"
						bind:value={source.interval}
						aria-describedby={describedBy}
					>
						{#each intervals as value (value)}
							<option {value}>{intervalLabel(value)}</option>
						{/each}
					</select>
				{/snippet}
			</Field>
			<Field
				id={id('download')}
				label={t('lists.downloadThrough')}
				hint={t('lists.downloadThroughHint')}
			>
				{#snippet children({ describedBy })}
					<select
						id={id('download')}
						class="input"
						bind:value={source.downloadRule}
						aria-describedby={describedBy}
					>
						<option value="">{t('downloadDirect')}</option>
						{#each downloadRules as name (name)}
							<option value={name}>{t('downloadViaRule', { rule: name })}</option>
						{/each}
					</select>
				{/snippet}
			</Field>
		{/if}
	</div>
</li>
