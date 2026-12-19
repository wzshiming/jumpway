<script lang="ts">
	import { tick, untrack } from 'svelte';
	import IconPlus from '~icons/lucide/plus';
	import IconRefresh from '~icons/lucide/refresh-cw';
	import IconTrash from '~icons/lucide/trash-2';
	import { configsApi, errorMessage } from '../../lib/api';
	import RuleRef from '../../lib/components/inspect/RuleRef.svelte';
	import Button from '../../lib/components/ui/Button.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import IconButton from '../../lib/components/ui/IconButton.svelte';
	import { t } from '../../lib/i18n.svelte';
	import {
		followDetected,
		listsDraftFrom,
		listsSnapshot,
		markListsSaved,
		newListDraft,
		newSourceDraft,
		readLists,
		savedSourceStatus,
		sourcesDetected,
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
	import { createSectionForm } from '../settings/sectionForm.svelte';
	import SettingsForm from '../settings/SettingsForm.svelte';
	import SourceFields from './SourceFields.svelte';

	// The lists the routing of the rules matches by name: each a card with its name, the rules typed
	// by hand, the files and URLs it gathers, each in a format of its own, and how they run. All of
	// them are saved together, as the config holds them.
	interface Props {
		stored: Lists;
		// The formats and their options, as the server has them.
		routing: Routing;
		// The rules whose routing matches by each list, by list name.
		users: Record<string, string[]>;
		// The proxy rules a URL can download through.
		proxyRules: string[];
		// The download rule of the configuration as saved, which a URL follows unless it chooses otherwise; '' downloads
		// it directly.
		downloadDefault: string;
		dirty?: boolean;
	}

	let {
		stored,
		routing,
		users,
		proxyRules,
		downloadDefault,
		dirty = $bindable(false)
	}: Props = $props();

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
			// A saved source is asked about afresh, as one put back to auto is told again.
			saves++;
			asked.clear();
			void statusPoller.refresh();
		}
	});

	// A download takes a while: the state of the lists is polled while the page is open.
	const statusPoller = createPoller({ load: configsApi.listStatus, intervalMs: STATUS_POLL_MS });
	const statuses = $derived(statusByName(statusPoller.data));
	$effect(() => untrack(() => statusPoller.subscribe()));
	// The server saves the format auto-detection told of a source that names none as its own: once
	// the state of such a source tells one, the lists are read again, and the form takes the formats
	// saved, without taking them for edits. Each source is asked about a few times at most, and an
	// answer a save overtook is left.
	let saves = 0;
	let following = false;
	const asked = new Map<string, number>();
	const FOLLOW_TRIES = 3;
	$effect(() => {
		const [draft, known, saving] = [form.draft, statuses, form.saving];
		if (saving) return;
		untrack(() => {
			const due = sourcesDetected(draft, known, routing).filter(
				(key) => (asked.get(key) ?? 0) < FOLLOW_TRIES
			);
			if (!due.length || following) return;
			for (const key of due) asked.set(key, (asked.get(key) ?? 0) + 1);
			following = true;
			const before = saves;
			configsApi
				.getLists()
				.then((stored) => {
					if (saves === before && !form.saving)
						form.follow((target) => followDetected(target, stored ?? [], routing));
				})
				.catch(() => {})
				.finally(() => (following = false));
		});
	});

	// The lists a refresh was asked for and not answered yet, by saved name.
	let refreshing = $state<Record<string, boolean>>({});

	const fieldId = (entry: ListDraft, field: string) => `list-${entry.id}-${field}`;
	const errorsOf = (entry: ListDraft): ListErrors => form.errors[entry.id] ?? {};
	const clear = (entry: ListDraft, field: 'name' | 'entries') => {
		if (form.errors[entry.id]) delete form.errors[entry.id][field];
	};
	const clearSource = (entry: ListDraft, id: number) => {
		delete form.errors[entry.id]?.sources?.[id];
		clear(entry, 'entries');
	};
	// The rules that keep a saved list as it is named.
	const usersOf = (entry: ListDraft): string[] => (entry.saved ? (users[entry.saved] ?? []) : []);
	// A saved list with saved sources has what to read again.
	const loadable = (entry: ListDraft): boolean =>
		!!entry.saved && entry.sources.some((source) => source.saved >= 0);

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

	function addSource(entry: ListDraft) {
		const source = newSourceDraft();
		entry.sources.push(source);
		clear(entry, 'entries');
		void focus(`${fieldId(entry, 'source-' + source.id)}-url`);
	}

	function removeSource(entry: ListDraft, index: number) {
		const [source] = entry.sources.splice(index, 1);
		delete form.errors[entry.id]?.sources?.[source.id];
		void focus(fieldId(entry, 'add-source'));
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
	shown
	title={t('page.lists')}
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
						data-list-state={status ? 'running' : 'new'}
					>
						{#if !status}
							<span class="text-fg-subtle">{t('lists.state.new')}</span>
						{:else}
							<span class="text-fg-muted" data-list-count>
								{t('lists.count', { count: status.entries })}
							</span>
							{#if loadable(entry)}
								<Button
									variant="ghost"
									disabled={refreshing[entry.saved] ||
										(status.sources ?? []).some((source) => source.loading)}
									onclick={() => void refresh(entry)}
								>
									<IconRefresh class="size-3.5" aria-hidden="true" />
									{t('lists.refresh')}
								</Button>
							{/if}
						{/if}
					</div>

					<div class="mt-3">
						<Field
							id={fieldId(entry, 'entries')}
							label={t('lists.entries')}
							hint={t('lists.entriesHint')}
							error={errors.entries ? t(errors.entries) : null}
							optional={entry.sources.length > 0}
						>
							{#snippet children({ describedBy, invalid })}
								<textarea
									id={fieldId(entry, 'entries')}
									class="textarea font-mono text-[13px]"
									rows="4"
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

					<section class="mt-3" aria-labelledby={fieldId(entry, 'sources')} data-list-sources>
						<h4 id={fieldId(entry, 'sources')} class="field-label">{t('lists.sources')}</h4>
						<p class="mb-2 text-xs text-fg-muted">{t('lists.sourcesHint')}</p>
						{#if entry.sources.length}
							<ol class="space-y-2">
								{#each entry.sources as source, at (source.id)}
									<SourceFields
										{source}
										index={at}
										idPrefix={fieldId(entry, 'source-' + source.id)}
										{routing}
										{proxyRules}
										{downloadDefault}
										error={errors.sources?.[source.id] ?? null}
										status={entry.saved ? savedSourceStatus(status, source) : undefined}
										onclear={() => clearSource(entry, source.id)}
										onremove={() => removeSource(entry, at)}
									/>
								{/each}
							</ol>
						{/if}
						<div class="mt-2">
							<Button
								id={fieldId(entry, 'add-source')}
								variant="ghost"
								onclick={() => addSource(entry)}
							>
								<IconPlus class="size-4" aria-hidden="true" />
								{t('lists.addSource')}
							</Button>
						</div>
					</section>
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
