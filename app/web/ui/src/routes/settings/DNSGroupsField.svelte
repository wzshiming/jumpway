<script lang="ts">
	import { tick } from 'svelte';
	import IconPlus from '~icons/lucide/plus';
	import IconTrash from '~icons/lucide/trash-2';
	import IconRefresh from '~icons/lucide/refresh-cw';
	import { configsApi, errorMessage } from '../../lib/api';
	import Button from '../../lib/components/ui/Button.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import IconButton from '../../lib/components/ui/IconButton.svelte';
	import {
		newDNSGroupDraft,
		ruleOfVia,
		VIA_DIRECT,
		VIA_OWN,
		viaRule,
		type DNSGroupDraft,
		type DNSGroupsErrors
	} from '../../lib/dnsSettings';
	import { t } from '../../lib/i18n.svelte';
	import { newSourceDraft, savedSourceStatus } from '../../lib/listsSettings';
	import { toasts } from '../../lib/toast.svelte';
	import type { ListStatus } from '../../lib/types';
	import SourceFields from '../lists/SourceFields.svelte';

	// The DNS, by name, as the DNS form edits them: a row each, added and removed here, one of which may be the default.
	interface Props {
		groups: DNSGroupDraft[];
		// The errors of the rows, by id, which an edit of a field clears.
		errors: DNSGroupsErrors;
		// Proxy rules, whose ways can carry the queries.
		proxyRules: string[];
		// The download rule of the configuration as saved, which a hosts file downloaded from a URL follows unless it
		// chooses otherwise; '' downloads it directly.
		downloadDefault: string;
		// How the hosts files of each DNS run, by the name it was saved by.
		hostsStatus?: Map<string, ListStatus>;
		// Asks for the state of the hosts files again.
		onrefreshed?: () => void;
	}

	let {
		groups = $bindable(),
		errors = $bindable(),
		proxyRules,
		downloadDefault,
		hostsStatus = new Map(),
		onrefreshed
	}: Props = $props();

	// The DNS whose hosts files a refresh was asked for and not answered yet, by saved name.
	let refreshing = $state<Record<string, boolean>>({});

	async function refresh(name: string) {
		if (refreshing[name]) return;
		refreshing[name] = true;
		try {
			await configsApi.refreshHostsFiles(name);
			toasts.success(t('dnsHostsFilesRefreshed', { name }));
			onrefreshed?.();
		} catch (reason) {
			toasts.error(errorMessage(reason));
		} finally {
			delete refreshing[name];
		}
	}

	const clearFile = (id: number, file: number) => {
		const row = errors[id];
		if (row?.hostsFiles?.[file] !== undefined) {
			const rest = { ...row.hostsFiles };
			delete rest[file];
			errors = { ...errors, [id]: { ...row, hostsFiles: rest } };
		}
	};

	async function addFile(group: DNSGroupDraft) {
		const file = newSourceDraft();
		group.hostsFiles.push(file);
		await tick();
		document.getElementById(`dns-group-${group.id}-hosts-file-${file.id}-url`)?.focus();
	}

	async function removeFile(group: DNSGroupDraft, index: number) {
		const [file] = group.hostsFiles.splice(index, 1);
		clearFile(group.id, file.id);
		await tick();
		document.getElementById(`dns-group-${group.id}-hosts-file-add`)?.focus();
	}

	// A rule a group names that is no longer a proxy rule stays selectable, so it is not silently replaced.
	const rulesFor = (via: string): string[] => {
		const current = ruleOfVia(via);
		return current !== null && !proxyRules.includes(current)
			? [current, ...proxyRules]
			: proxyRules;
	};

	const clearError = (id: number, field: 'name' | 'servers' | 'idle' | 'hosts') => {
		const row = errors[id];
		if (row?.[field]) errors = { ...errors, [id]: { ...row, [field]: undefined } };
	};

	async function add() {
		const group = newDNSGroupDraft();
		groups.push(group);
		await tick();
		document.getElementById(`dns-group-${group.id}-name`)?.focus();
	}

	// One DNS at most is the default: turning one on turns the others off.
	function setDefault(id: number, on: boolean) {
		for (const group of groups) group.isDefault = on && group.id === id;
	}

	function remove(id: number) {
		groups = groups.filter((group) => group.id !== id);
	}
</script>

{#if groups.length === 0}
	<p class="text-sm text-fg-muted" data-dns-groups-empty>{t('dnsGroupsEmpty')}</p>
{/if}
<ul class="flex flex-col gap-4">
	{#each groups as group (group.id)}
		{@const rowErrors = errors[group.id] ?? {}}
		{@const prefix = `dns-group-${group.id}`}
		{@const status = group.from === null ? undefined : hostsStatus.get(group.from)}
		<li class="rounded-lg border border-line bg-surface p-3" data-dns-group={group.name}>
			<div class="flex items-end gap-2">
				<div class="min-w-0 flex-1">
					<Field
						id="{prefix}-name"
						label={t('dnsGroupName')}
						error={rowErrors.name ? t(rowErrors.name) : null}
					>
						{#snippet children({ describedBy, invalid })}
							<input
								id="{prefix}-name"
								class="input font-mono text-[13px]"
								type="text"
								bind:value={group.name}
								oninput={() => clearError(group.id, 'name')}
								aria-invalid={invalid || undefined}
								aria-describedby={describedBy}
								autocapitalize="off"
								spellcheck="false"
							/>
						{/snippet}
					</Field>
				</div>
				<label class="inline-flex h-8 items-center gap-2 text-sm" data-dns-default>
					<input
						id="{prefix}-default"
						type="checkbox"
						role="switch"
						class="switch"
						checked={group.isDefault}
						onchange={(event) => setDefault(group.id, event.currentTarget.checked)}
					/>
					{t('dnsGroupDefault')}
				</label>
				<IconButton
					id="{prefix}-remove"
					label={t('dnsGroupRemove', { name: group.name || t('dnsGroupUnnamed') })}
					onclick={() => remove(group.id)}
				>
					<IconTrash class="size-4" aria-hidden="true" />
				</IconButton>
			</div>
			<div class="mt-3">
				<Field
					id="{prefix}-servers"
					label={t('dnsServers')}
					help={t('dnsGroupServersHelp')}
					error={rowErrors.servers ? t(rowErrors.servers) : null}
				>
					{#snippet children({ describedBy, invalid })}
						<textarea
							id="{prefix}-servers"
							class="textarea font-mono text-[13px]"
							rows="3"
							placeholder={t('dnsGroupServersPlaceholder')}
							bind:value={group.servers}
							oninput={() => clearError(group.id, 'servers')}
							aria-invalid={invalid || undefined}
							aria-describedby={describedBy}
							autocapitalize="off"
							spellcheck="false"></textarea>
					{/snippet}
				</Field>
			</div>
			<div class="mt-3 grid items-start gap-4 sm:grid-cols-2">
				<Field id="{prefix}-via" label={t('dnsVia')} help={t('dnsGroupViaHelp')}>
					{#snippet children({ describedBy })}
						<select
							id="{prefix}-via"
							class="input"
							bind:value={group.via}
							aria-describedby={describedBy}
						>
							<option value={VIA_OWN}>{t('dnsViaOwn')}</option>
							<option value={VIA_DIRECT}>{t('dnsViaDirect')}</option>
							{#each rulesFor(group.via) as name (name)}
								<option value={viaRule(name)}>{t('downloadViaRule', { rule: name })}</option>
							{/each}
						</select>
					{/snippet}
				</Field>
				<Field
					id="{prefix}-idle"
					label={t('dnsIdle')}
					help={t('dnsGroupIdleHelp')}
					error={rowErrors.idle ? t(rowErrors.idle) : null}
				>
					{#snippet children({ describedBy, invalid })}
						<input
							id="{prefix}-idle"
							class="input font-mono text-[13px]"
							type="text"
							inputmode="numeric"
							placeholder="10"
							bind:value={group.idle}
							oninput={() => clearError(group.id, 'idle')}
							aria-invalid={invalid || undefined}
							aria-describedby={describedBy}
						/>
					{/snippet}
				</Field>
			</div>
			<div class="mt-3 grid items-start gap-4 sm:grid-cols-2">
				<Field
					id="{prefix}-hosts"
					label={t('dnsHosts')}
					help={t('dnsHostsHelp')}
					error={rowErrors.hosts ? t(rowErrors.hosts) : null}
				>
					{#snippet children({ describedBy, invalid })}
						<textarea
							id="{prefix}-hosts"
							class="textarea font-mono text-[13px]"
							rows="3"
							placeholder={t('dnsHostsPlaceholder')}
							bind:value={group.hosts}
							oninput={() => clearError(group.id, 'hosts')}
							aria-invalid={invalid || undefined}
							aria-describedby={describedBy}
							autocapitalize="off"
							spellcheck="false"></textarea>
					{/snippet}
				</Field>
				<Field
					id="{prefix}-system-hosts"
					label={t('dnsSystemHosts')}
					help={t('dnsSystemHostsHelp')}
				>
					{#snippet children({ describedBy })}
						<select
							id="{prefix}-system-hosts"
							class="input"
							bind:value={group.systemHosts}
							aria-describedby={describedBy}
						>
							<option value="">{t('dnsSystemHosts.off')}</option>
							<option value="on">{t('dnsSystemHosts.on')}</option>
						</select>
					{/snippet}
				</Field>
			</div>
			<section class="mt-3" aria-labelledby="{prefix}-hosts-files" data-hosts-files>
				<div class="flex flex-wrap items-center gap-x-3">
					<h4 id="{prefix}-hosts-files" class="field-label">{t('dnsHostsFiles')}</h4>
					{#if status && group.hostsFiles.some((file) => file.saved >= 0)}
						<span class="text-xs text-fg-muted" data-hosts-files-count>
							{t('dnsHostsFileCount', { count: status.entries })}
						</span>
						<Button
							variant="ghost"
							disabled={refreshing[status.name] ||
								(status.sources ?? []).some((source) => source.loading)}
							onclick={() => void refresh(status.name)}
						>
							<IconRefresh class="size-3.5" aria-hidden="true" />
							{t('lists.refresh')}
						</Button>
					{/if}
				</div>
				<p class="mb-2 text-xs text-fg-muted">{t('dnsHostsFilesHelp')}</p>
				{#if group.hostsFiles.length}
					<ol class="space-y-2">
						{#each group.hostsFiles as file, index (file.id)}
							<SourceFields
								source={file}
								{index}
								idPrefix="{prefix}-hosts-file-{file.id}"
								routing={null}
								{proxyRules}
								{downloadDefault}
								error={rowErrors.hostsFiles?.[file.id] ?? null}
								status={savedSourceStatus(status, file)}
								countKey="dnsHostsFileCount"
								onclear={() => clearFile(group.id, file.id)}
								onremove={() => void removeFile(group, index)}
							/>
						{/each}
					</ol>
				{/if}
				<Button id="{prefix}-hosts-file-add" variant="ghost" onclick={() => void addFile(group)}>
					<IconPlus class="size-4" aria-hidden="true" />
					{t('dnsHostsFileAdd')}
				</Button>
			</section>
		</li>
	{/each}
</ul>
<div class="mt-3">
	<Button id="dns-group-add" variant="secondary" onclick={() => void add()}>
		<IconPlus class="size-4" aria-hidden="true" />
		{t('dnsGroupAdd')}
	</Button>
</div>
