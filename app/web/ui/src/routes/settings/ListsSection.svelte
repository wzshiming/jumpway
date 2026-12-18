<script lang="ts">
	import { tick, untrack } from 'svelte';
	import IconLoader from '~icons/lucide/loader-circle';
	import IconPlus from '~icons/lucide/plus';
	import IconRefresh from '~icons/lucide/refresh-cw';
	import IconTrash from '~icons/lucide/trash-2';
	import { configsApi, errorMessage } from '../../lib/api';
	import RuleRef from '../../lib/components/inspect/RuleRef.svelte';
	import Button from '../../lib/components/ui/Button.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import IconButton from '../../lib/components/ui/IconButton.svelte';
	import Time from '../../lib/components/ui/Time.svelte';
	import { around, t, tOr } from '../../lib/i18n.svelte';
	import {
		formatChoices,
		LIST_INTERVALS,
		LIST_SOURCES,
		listsDraftFrom,
		listsSnapshot,
		listState,
		markListsSaved,
		newListDraft,
		optionsOf,
		readLists,
		statusByName,
		type ListDraft,
		type ListErrors,
		type ListsDraft,
		type ListsErrors
	} from '../../lib/listsSettings';
	import { createPoller } from '../../lib/polling.svelte';
	import { ruleRoute } from '../../lib/routes';
	import { sectionHelp } from '../../lib/settingsSections.svelte';
	import { toasts } from '../../lib/toast.svelte';
	import type { Lists, Routing } from '../../lib/types';
	import { createSectionForm } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// The lists the routing of the rules matches by name: each a card with its name, the file or
	// URL it reads in a format of its own, the rules typed by hand, and how it runs. All of them are
	// saved together, as the config holds them.
	interface Props {
		stored: Lists;
		// The formats and their options, as the server has them.
		routing: Routing;
		// The rules whose routing matches by each list, by list name.
		users: Record<string, string[]>;
		// Proxy rules, which can download the URL of a list.
		proxyRules: string[];
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, routing, users, proxyRules, shown, dirty = $bindable(false) }: Props = $props();

	const STATUS_POLL_MS = 3_000;

	const form = createSectionForm<ListsDraft, Lists, ListsErrors>({
		section: 'lists',
		draftFrom: () => listsDraftFrom(stored),
		snapshot: (draft) => listsSnapshot(draft, routing),
		read: (draft) => {
			const result = readLists(draft, routing);
			return result.ok ? { ok: true, body: result.lists } : { ok: false, errors: result.errors };
		},
		put: (body) => configsApi.updateLists(body),
		ondirty: (value) => (dirty = value),
		// The lists now run under the names of the form: their state is asked for at once.
		saved: (_body, draft) => {
			markListsSaved(draft);
			void statusPoller.refresh();
		}
	});

	// A download takes a while: the state of the lists is polled while this section is shown, not
	// while another section of the page is, which keeps this one mounted.
	const statusPoller = createPoller({ load: configsApi.listStatus, intervalMs: STATUS_POLL_MS });
	const statuses = $derived(statusByName(statusPoller.data));
	$effect(() => {
		if (shown) return untrack(() => statusPoller.subscribe());
	});

	// The lists a refresh was asked for and not answered yet, by saved name.
	let refreshing = $state<Record<string, boolean>>({});

	const fieldId = (entry: ListDraft, field: string) => `list-${entry.id}-${field}`;
	const errorsOf = (entry: ListDraft): ListErrors => form.errors[entry.id] ?? {};
	const clear = (entry: ListDraft, field: keyof ListErrors) => {
		if (form.errors[entry.id]) delete form.errors[entry.id][field];
	};
	// The rules that keep a saved list as it is named.
	const usersOf = (entry: ListDraft): string[] => (entry.saved ? (users[entry.saved] ?? []) : []);

	const intervalLabel = (value: string): string =>
		value === '' ? t('lists.interval.') : tOr('interval.' + value, value);
	// A saved interval outside the offered ones stays selectable.
	const intervalsFor = (entry: ListDraft): string[] =>
		(LIST_INTERVALS as readonly string[]).includes(entry.interval)
			? [...LIST_INTERVALS]
			: [...LIST_INTERVALS, entry.interval];

	// A saved rule that is no longer a proxy rule stays selectable, so it is not silently replaced.
	const downloadRulesFor = (entry: ListDraft): string[] =>
		entry.downloadRule && !proxyRules.includes(entry.downloadRule)
			? [entry.downloadRule, ...proxyRules]
			: proxyRules;

	async function focus(id: string) {
		await tick();
		document.getElementById(id)?.focus();
	}

	function add() {
		const entry = newListDraft();
		form.draft.lists.push(entry);
		void focus(fieldId(entry, 'name'));
	}

	function remove(index: number) {
		const [entry] = form.draft.lists.splice(index, 1);
		delete form.errors[entry.id];
		void focus('lists-add');
	}

	async function refresh(entry: ListDraft) {
		const name = entry.saved;
		if (!name || refreshing[name]) return;
		refreshing[name] = true;
		try {
			await configsApi.refreshList(name);
			toasts.success(t('lists.refreshed', { name }));
			await statusPoller.refresh();
		} catch (reason) {
			toasts.error(errorMessage(reason));
		} finally {
			delete refreshing[name];
		}
	}
</script>

<SettingsForm
	section="lists"
	{shown}
	title={t('settingsSection.lists')}
	help={sectionHelp('lists', routing.cache_dir)}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
	bind:form={form.element}
	data-lists
>
	{#if form.draft.lists.length}
		<ol class="space-y-3">
			{#each form.draft.lists as entry, index (entry.id)}
				{@const errors = errorsOf(entry)}
				{@const usedBy = usersOf(entry)}
				{@const status = entry.saved ? statuses.get(entry.saved) : undefined}
				{@const state = status ? listState(status, entry.savedSource) : null}
				{@const options = entry.source === 'none' ? [] : optionsOf(routing, entry.format)}
				<li
					class="rounded-lg border border-line bg-surface p-3"
					aria-labelledby={fieldId(entry, 'title')}
					data-list={entry.name.trim()}
				>
					<h3 id={fieldId(entry, 'title')} class="sr-only">
						{entry.name.trim() || t('lists.title', { number: index + 1 })}
					</h3>
					<div class="flex items-end gap-2">
						<div class="min-w-0 flex-1 sm:max-w-xs">
							<Field
								id={fieldId(entry, 'name')}
								label={t('lists.name')}
								hint={t('lists.nameHint')}
								error={errors.name ? t(errors.name) : null}
							>
								{#snippet children({ describedBy, invalid })}
									<input
										id={fieldId(entry, 'name')}
										class="input font-mono text-[13px]"
										type="text"
										bind:value={entry.name}
										oninput={() => clear(entry, 'name')}
										readonly={usedBy.length > 0}
										required
										aria-invalid={invalid || undefined}
										aria-describedby={describedBy}
										spellcheck="false"
										autocapitalize="none"
									/>
								{/snippet}
							</Field>
						</div>
						<!-- Level with the input, whatever the error under it. -->
						<div class={errors.name ? 'self-start pt-[22px]' : ''}>
							<IconButton
								label={t('lists.delete')}
								disabled={usedBy.length > 0}
								onclick={() => remove(index)}
							>
								<IconTrash class="size-4" aria-hidden="true" />
							</IconButton>
						</div>
					</div>
					{#if usedBy.length}
						<!-- The rules select the list, never the other way: each chip opens the rule, where that is done. -->
						<div class="mt-1.5 flex flex-wrap items-center gap-1.5 text-xs" data-list-users>
							<span class="text-fg-subtle">{t('lists.usedBy')}</span>
							{#each usedBy as rule (rule)}
								<RuleRef name={rule} href={ruleRoute(rule)} />
							{/each}
							<span class="text-fg-muted">{t('lists.usedByHint')}</span>
						</div>
					{/if}

					<div
						class="mt-2 flex min-h-8 flex-wrap items-center gap-x-3 gap-y-1 text-xs"
						data-list-state={state ?? 'new'}
					>
						{#if !status || !state}
							<span class="text-fg-subtle">{t('lists.state.new')}</span>
						{:else}
							{#if state === 'loading'}
								<span class="inline-flex items-center gap-1 text-fg-muted" role="status">
									<IconLoader class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
									{t('lists.state.loading')}
								</span>
							{:else if state === 'waiting'}
								<span class="text-fg-muted">{t('lists.state.waiting')}</span>
							{/if}
							<span class="text-fg-muted" data-list-count>
								{t('lists.count', { count: status.entries })}
							</span>
							{#if status.skipped}
								<span class="text-warning" data-list-skipped>
									{t('lists.skipped', { count: status.skipped })}
								</span>
							{/if}
							{#if status.updated && entry.savedSource !== 'none'}
								{@const [before, after] = around('lists.updated', 'time')}
								<span class="text-fg-muted">
									{before}<Time value={status.updated} mode="ago" />{after}
								</span>
							{/if}
							{#if entry.savedSource !== 'none'}
								<Button
									variant="ghost"
									disabled={status.loading || refreshing[entry.saved]}
									onclick={() => void refresh(entry)}
								>
									<IconRefresh class="size-3.5" aria-hidden="true" />
									{t('lists.refresh')}
								</Button>
							{/if}
							{#if status.error}
								<p
									class="basis-full [overflow-wrap:anywhere] text-danger"
									role="status"
									data-list-error
								>
									{t('lists.state.failed', { error: status.error })}
								</p>
							{/if}
						{/if}
					</div>

					<fieldset class="mt-3">
						<legend class="field-label">{t('lists.source')}</legend>
						<div class="segment">
							{#each LIST_SOURCES as source (source)}
								<label>
									<input
										type="radio"
										name={fieldId(entry, 'source')}
										value={source}
										bind:group={entry.source}
										onchange={() => {
											clear(entry, 'location');
											clear(entry, 'entries');
										}}
									/>
									{t(`lists.source.${source}`)}
								</label>
							{/each}
						</div>
					</fieldset>

					{#if entry.source !== 'none'}
						<div class="mt-3 grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
							{#if entry.source === 'file'}
								<Field
									id={fieldId(entry, 'file')}
									label={t('lists.file')}
									hint={t('lists.fileHint')}
									error={errors.location ? t(errors.location) : null}
								>
									{#snippet children({ describedBy, invalid })}
										<input
											id={fieldId(entry, 'file')}
											class="input font-mono text-[13px]"
											type="text"
											bind:value={entry.file}
											oninput={() => clear(entry, 'location')}
											placeholder="./lists/mine.txt"
											aria-invalid={invalid || undefined}
											aria-describedby={describedBy}
											spellcheck="false"
											autocapitalize="none"
										/>
									{/snippet}
								</Field>
							{:else}
								<Field
									id={fieldId(entry, 'url')}
									label={t('lists.url')}
									hint={t('lists.urlHint')}
									error={errors.location ? t(errors.location) : null}
								>
									{#snippet children({ describedBy, invalid })}
										<input
											id={fieldId(entry, 'url')}
											class="input font-mono text-[13px]"
											type="url"
											bind:value={entry.url}
											oninput={() => clear(entry, 'location')}
											placeholder="https://example.com/list.txt"
											aria-invalid={invalid || undefined}
											aria-describedby={describedBy}
											spellcheck="false"
											autocapitalize="none"
										/>
									{/snippet}
								</Field>
							{/if}
							<Field
								id={fieldId(entry, 'format')}
								label={t('lists.format')}
								hint={t('lists.formatHint')}
							>
								{#snippet children({ describedBy })}
									<select
										id={fieldId(entry, 'format')}
										class="input"
										bind:value={
											() => entry.format || routing.default_format,
											(value) => (entry.format = value === routing.default_format ? '' : value)
										}
										aria-describedby={describedBy}
									>
										{#each formatChoices(routing, entry.format) as format (format.name)}
											<option value={format.name}>
												{tOr('lists.format.' + format.name, format.name)}
											</option>
										{/each}
									</select>
								{/snippet}
							</Field>
							{#each options as option (option)}
								{@const scoped = `${entry.format || routing.default_format}.${option}`}
								<Field
									id={fieldId(entry, 'option-' + option)}
									label={tOr('lists.option.' + scoped, option)}
									hint={tOr('lists.optionHint.' + scoped, t('lists.optionHint'))}
									optional
								>
									{#snippet children({ describedBy })}
										<input
											id={fieldId(entry, 'option-' + option)}
											class="input font-mono text-[13px]"
											type="text"
											bind:value={
												() => entry.options[option] ?? '',
												(value) => (entry.options[option] = value)
											}
											aria-describedby={describedBy}
											spellcheck="false"
											autocapitalize="none"
										/>
									{/snippet}
								</Field>
							{/each}
							{#if entry.source === 'url'}
								<Field id={fieldId(entry, 'interval')} label={t('lists.interval')}>
									{#snippet children({ describedBy })}
										<select
											id={fieldId(entry, 'interval')}
											class="input"
											bind:value={entry.interval}
											aria-describedby={describedBy}
										>
											{#each intervalsFor(entry) as value (value)}
												<option {value}>{intervalLabel(value)}</option>
											{/each}
										</select>
									{/snippet}
								</Field>
								<Field
									id={fieldId(entry, 'download')}
									label={t('lists.downloadRule')}
									hint={t('lists.downloadRuleHint')}
								>
									{#snippet children({ describedBy })}
										<select
											id={fieldId(entry, 'download')}
											class="input"
											bind:value={entry.downloadRule}
											aria-describedby={describedBy}
										>
											<option value="">{t('downloadDirect')}</option>
											{#each downloadRulesFor(entry) as name (name)}
												<option value={name}>{t('downloadViaRule', { rule: name })}</option>
											{/each}
										</select>
									{/snippet}
								</Field>
							{/if}
						</div>
					{/if}

					<div class="mt-3">
						<Field
							id={fieldId(entry, 'entries')}
							label={t('lists.entries')}
							hint={t('lists.entriesHint')}
							error={errors.entries ? t(errors.entries) : null}
							optional={entry.source !== 'none'}
						>
							{#snippet children({ describedBy, invalid })}
								<textarea
									id={fieldId(entry, 'entries')}
									class="textarea font-mono text-[13px]"
									rows="5"
									bind:value={entry.entries}
									oninput={() => clear(entry, 'entries')}
									placeholder={'example.com\n.example.org\nkeyword:ads\n10.0.0.0/8'}
									aria-invalid={invalid || undefined}
									aria-describedby={describedBy}
									spellcheck="false"
									autocapitalize="none"></textarea>
							{/snippet}
						</Field>
					</div>
				</li>
			{/each}
		</ol>
	{:else}
		<p class="text-sm text-fg-muted" data-lists-empty>{t('lists.empty')}</p>
	{/if}
	<div class="mt-3">
		<Button id="lists-add" variant="secondary" onclick={add}>
			<IconPlus class="size-4" aria-hidden="true" />
			{t('lists.add')}
		</Button>
	</div>
</SettingsForm>
