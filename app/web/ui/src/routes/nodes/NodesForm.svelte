<script lang="ts">
	import { tick, untrack } from 'svelte';
	import IconPlus from '~icons/lucide/plus';
	import IconTrash from '~icons/lucide/trash-2';
	import { configsApi } from '../../lib/api';
	import RuleRef from '../../lib/components/inspect/RuleRef.svelte';
	import ProxyEntries from '../../lib/components/rules/ProxyEntries.svelte';
	import UrlBuilderDialog from '../../lib/components/rules/UrlBuilderDialog.svelte';
	import Button from '../../lib/components/ui/Button.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import IconButton from '../../lib/components/ui/IconButton.svelte';
	import { redactCredentials } from '../../lib/format';
	import { t } from '../../lib/i18n.svelte';
	import { list } from '../../lib/list';
	import { nodeIndex } from '../../lib/nodeIndex.svelte';
	import { isURLEntry } from '../../lib/nodes';
	import {
		draftNodes,
		markNodesSaved,
		newNodeDraft,
		nodesDraftFrom,
		nodesSnapshot,
		readNodes,
		removeNode,
		renamedNodes,
		type NodeDraft,
		type NodeErrors,
		type NodesDraft,
		type NodesErrors
	} from '../../lib/nodesSettings';
	import { ruleRoute } from '../../lib/routes';
	import { sectionHelp } from '../../lib/settingsSections.svelte';
	import type { Nodes, NodesChange, ProxyNode } from '../../lib/types';
	import { createSectionForm } from '../settings/sectionForm.svelte';
	import SettingsForm from '../settings/SettingsForm.svelte';

	// The nodes the hops of the rules name: each a card with its name and its entries, proxy URLs and
	// the names of other nodes, edited as the URLs of a hop are; and the SSH config whose hosts are
	// nodes too. All of them are saved together, as the config holds them.
	interface Props {
		stored: Nodes;
		// Reads the nodes again, for the hosts of the SSH config and the rules that name each as
		// saved.
		reload: () => Promise<Nodes>;
		dirty?: boolean;
	}

	let { stored, reload, dirty = $bindable(false) }: Props = $props();

	// What the server tells beside the nodes, read again after each save.
	let view = $state<Nodes>(untrack(() => stored));
	// The hops of the other pages tell what the nodes stand for as this page read them.
	$effect(() => nodeIndex.set(view));

	const form = createSectionForm<NodesDraft, NodesChange, NodesErrors>({
		section: 'nodes',
		draftFrom: () => nodesDraftFrom(stored),
		snapshot: nodesSnapshot,
		read: (draft) => {
			const result = readNodes(
				draft,
				sshNodes.map((node) => node.name)
			);
			return result.ok ? { ok: true, body: result.change } : { ok: false, errors: result.errors };
		},
		put: (body) => configsApi.updateNodes(body),
		ondirty: (value) => (dirty = value),
		saved: (_body, draft) => {
			markNodesSaved(draft);
			reload()
				.then((next) => (view = next))
				.catch(() => {});
		}
	});

	const sshNodes = $derived(list(view.ssh_nodes));
	const users = $derived(view.users ?? {});

	const fieldId = (node: NodeDraft, field: string) => `node-${node.id}-${field}`;
	const errorsOf = (node: NodeDraft): NodeErrors => form.errors[node.id] ?? {};
	const clear = (node: NodeDraft, field: 'name') => {
		if (form.errors[node.id]) delete form.errors[node.id][field];
	};
	const clearEntry = (node: NodeDraft, id: number) => {
		delete form.errors[node.id]?.urls?.[id];
	};
	// The rules that name a saved node by its saved name.
	const usersOf = (node: NodeDraft): string[] => (node.saved ? (users[node.saved] ?? []) : []);

	// The nodes an entry can name, as the draft has them now, and those offered to each node: the
	// others that do not lead back to it.
	const known = $derived(draftNodes(form.draft, sshNodes));
	function choices(node: NodeDraft): ProxyNode[] {
		const own = node.name.trim();
		const leadsBack = (name: string, seen: Set<string>): boolean => {
			if (name === own) return true;
			const other = known.get(name);
			if (!other || seen.has(name)) return false;
			seen.add(name);
			return list(other.entries).some((entry) => !isURLEntry(entry) && leadsBack(entry, seen));
		};
		return [...known.values()].filter(
			(other) => !leadsBack(other.name, new Set()) && !(other.name in renamedNodes(form.draft))
		);
	}

	async function focus(id: string) {
		await tick();
		document.getElementById(id)?.focus();
	}

	function add() {
		const node = newNodeDraft();
		form.draft.nodes.push(node);
		void focus(fieldId(node, 'name'));
	}

	function remove(index: number) {
		const node = removeNode(form.draft, index);
		delete form.errors[node.id];
		void focus('nodes-add');
	}

	let builder = $state<ReturnType<typeof UrlBuilderDialog>>();

	const build = async (current: string): Promise<string | null> =>
		(await builder?.open(current)) ?? null;
</script>

<SettingsForm
	section="nodes"
	shown
	title={t('page.nodes')}
	help={sectionHelp('nodes')}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
	bind:form={form.element}
	data-nodes
>
	{#if form.draft.nodes.length}
		<ol class="space-y-3">
			{#each form.draft.nodes as node, index (node.id)}
				{@const errors = errorsOf(node)}
				{@const usedBy = usersOf(node)}
				<li
					class="rounded-lg border border-line bg-surface p-3"
					aria-labelledby={fieldId(node, 'title')}
					data-node={node.name.trim()}
				>
					<h3 id={fieldId(node, 'title')} class="sr-only">
						{node.name.trim() || t('nodes.title', { number: index + 1 })}
					</h3>
					<div class="flex items-end gap-2">
						<div class="min-w-0 flex-1 sm:max-w-xs">
							<Field
								id={fieldId(node, 'name')}
								label={t('nodes.name')}
								hint={t('nodes.nameHint')}
								error={errors.name ? t(errors.name) : null}
							>
								{#snippet children({ describedBy, invalid })}
									<input
										id={fieldId(node, 'name')}
										class="input font-mono text-[13px]"
										type="text"
										bind:value={node.name}
										oninput={() => clear(node, 'name')}
										required
										aria-invalid={invalid || undefined}
										aria-describedby={describedBy}
										spellcheck="false"
										autocapitalize="none"
										autocomplete="off"
									/>
								{/snippet}
							</Field>
						</div>
						<div class={errors.name ? 'self-start pt-[22px]' : ''}>
							<IconButton
								label={t('nodes.delete')}
								disabled={usedBy.length > 0}
								onclick={() => remove(index)}
							>
								<IconTrash class="size-4" aria-hidden="true" />
							</IconButton>
						</div>
					</div>
					{#if usedBy.length}
						<div class="mt-1.5 flex flex-wrap items-center gap-1.5 text-xs" data-node-users>
							<span class="text-fg-subtle">{t('nodes.usedBy')}</span>
							{#each usedBy as rule (rule)}
								<RuleRef name={rule} href={ruleRoute(rule)} />
							{/each}
							<span class="text-fg-muted">{t('nodes.usedByHint')}</span>
						</div>
					{/if}

					<section class="mt-3" aria-labelledby={fieldId(node, 'entries')} data-node-entries>
						<h4 id={fieldId(node, 'entries')} class="field-label">{t('nodes.entries')}</h4>
						<p class="mb-2 text-xs text-fg-muted">{t('nodes.entriesHint')}</p>
						<ProxyEntries
							bind:urls={node.entries}
							errors={errors.urls}
							onclear={(id) => clearEntry(node, id)}
							idPrefix={fieldId(node, 'entry')}
							addId={fieldId(node, 'add-entry')}
							{known}
							choices={choices(node)}
							{build}
						/>
					</section>
				</li>
			{/each}
		</ol>
	{:else}
		<p class="text-sm text-fg-muted" data-nodes-empty>{t('nodes.empty')}</p>
	{/if}
	<div class="mt-3">
		<Button id="nodes-add" variant="secondary" onclick={add}>
			<IconPlus class="size-4" aria-hidden="true" />
			{t('nodes.add')}
		</Button>
	</div>

	<section class="mt-6" aria-labelledby="nodes-ssh-title" data-nodes-ssh>
		<h3 id="nodes-ssh-title" class="text-sm font-medium">{t('nodes.ssh')}</h3>
		<p class="mt-0.5 mb-3 text-xs text-fg-muted">{t('nodes.sshHint')}</p>
		<label class="flex items-center gap-2 text-sm">
			<input
				id="nodes-ssh-enabled"
				type="checkbox"
				role="switch"
				class="switch"
				bind:checked={form.draft.ssh}
			/>
			{t('nodes.sshEnabled')}
		</label>
		{#if form.draft.ssh}
			<div class="mt-3 sm:max-w-md">
				<Field
					id="nodes-ssh-file"
					label={t('nodes.sshFile')}
					hint={t('nodes.sshFileHint')}
					optional
				>
					{#snippet children({ describedBy })}
						<input
							id="nodes-ssh-file"
							class="input font-mono text-[13px]"
							type="text"
							bind:value={form.draft.sshFile}
							placeholder="~/.ssh/config"
							aria-describedby={describedBy}
							spellcheck="false"
							autocomplete="off"
							autocapitalize="none"
						/>
					{/snippet}
				</Field>
			</div>
			<div class="mt-3 text-xs" data-nodes-ssh-state>
				{#if !view.ssh_config?.enabled || (view.ssh_config.file ?? '') !== form.draft.sshFile.trim()}
					<p class="text-fg-muted">{t('nodes.sshSave')}</p>
				{:else if view.ssh_error}
					<p class="text-danger" role="alert">{t('nodes.sshError', { error: view.ssh_error })}</p>
				{:else if sshNodes.length}
					<p class="field-label">{t('nodes.sshNodes')}</p>
					<ul class="mt-1 space-y-1" data-ssh-nodes>
						{#each sshNodes as node (node.name)}
							{@const usedBy = users[node.name] ?? []}
							<li class="flex flex-wrap items-center gap-x-2 gap-y-1" data-ssh-node={node.name}>
								<span class="font-mono text-[12px] text-fg">{node.name}</span>
								<span class="min-w-0 truncate font-mono text-[12px] text-fg-muted">
									{list(node.entries).map(redactCredentials).join(', ')}
								</span>
								{#each usedBy as rule (rule)}
									<RuleRef name={rule} href={ruleRoute(rule)} />
								{/each}
							</li>
						{/each}
					</ul>
				{:else}
					<p class="text-fg-muted">
						{t('nodes.sshNone', { file: view.ssh_config.file || '~/.ssh/config' })}
					</p>
				{/if}
			</div>
		{/if}
	</section>
</SettingsForm>

<UrlBuilderDialog bind:this={builder} />
