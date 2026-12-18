<script lang="ts">
	import { tick } from 'svelte';
	import IconPlus from '~icons/lucide/plus';
	import IconTrash from '~icons/lucide/trash-2';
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

	// The DNS, by name, as the DNS form edits them: a row each, added and removed here, one of which may be the default.
	interface Props {
		groups: DNSGroupDraft[];
		// The errors of the rows, by id, which an edit of a field clears.
		errors: DNSGroupsErrors;
		// Proxy rules, whose ways can carry the queries.
		proxyRules: string[];
	}

	let { groups = $bindable(), errors = $bindable(), proxyRules }: Props = $props();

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
		</li>
	{/each}
</ul>
<div class="mt-3">
	<Button id="dns-group-add" variant="secondary" onclick={() => void add()}>
		<IconPlus class="size-4" aria-hidden="true" />
		{t('dnsGroupAdd')}
	</Button>
</div>
