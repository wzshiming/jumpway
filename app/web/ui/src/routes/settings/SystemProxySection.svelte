<script lang="ts">
	import { tick } from 'svelte';
	import IconPlus from '~icons/lucide/plus';
	import IconTrash from '~icons/lucide/trash-2';
	import { configsApi } from '../../lib/api';
	import Button from '../../lib/components/ui/Button.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import IconButton from '../../lib/components/ui/IconButton.svelte';
	import { t } from '../../lib/i18n.svelte';
	import {
		commandDraft,
		readSystemProxy,
		SYSTEM_PROXY_PROTOCOLS,
		systemProxyChanged,
		systemProxyDraftFrom,
		systemProxySnapshot,
		type SystemProxyDraft,
		type SystemProxyErrors
	} from '../../lib/systemProxySettings';
	import type { SystemProxy } from '../../lib/types';
	import { createSectionForm, type SectionRead } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// How the system proxy is set, and what Copy Proxy Command copies; fields left at their
	// defaults are not saved.
	interface Props {
		stored: SystemProxy;
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, shown, dirty = $bindable(false) }: Props = $props();

	const form = createSectionForm({
		section: 'system-proxy',
		draftFrom: () => systemProxyDraftFrom(stored),
		snapshot: systemProxySnapshot,
		read: (draft): SectionRead<SystemProxy, SystemProxyErrors> => {
			const result = readSystemProxy(draft);
			return result.ok ? { ok: true, body: result.systemProxy } : result;
		},
		put: (body) => configsApi.updateSystemProxy(body),
		ondirty: (value) => (dirty = value)
	});
	const mods = $derived(systemProxyChanged(form.draft));

	const reset = <K extends keyof SystemProxyDraft>(key: K) =>
		form.reset(key, systemProxyDraftFrom(null)[key]);

	// The errors of the item with id, which editing a field of it clears.
	const commandError = (id: number) => form.errors.commands?.[id];
	function clearCommandError(id: number, field: 'name' | 'command') {
		const error = form.errors.commands?.[id];
		if (error)
			form.errors.commands = { ...form.errors.commands, [id]: { ...error, [field]: undefined } };
	}
	const commandId = (id: number, field: 'name' | 'command') =>
		`system-proxy-command-${id}-${field}`;

	// A new item goes last and takes the focus.
	async function addCommand() {
		const command = commandDraft();
		form.draft.commands = [...form.draft.commands, command];
		await tick();
		document.getElementById(commandId(command.id, 'name'))?.focus();
	}

	// Removing an item hands the focus to the next one, or else to the add button.
	async function removeCommand(id: number) {
		const index = form.draft.commands.findIndex((command) => command.id === id);
		form.draft.commands = form.draft.commands.filter((command) => command.id !== id);
		clearCommandError(id, 'name');
		clearCommandError(id, 'command');
		await tick();
		const next = form.draft.commands[index];
		(next
			? document.getElementById(commandId(next.id, 'name'))
			: document.getElementById('system-proxy-command-add')
		)?.focus();
	}

	const LABELS: Record<(typeof SYSTEM_PROXY_PROTOCOLS)[number], string> = {
		http: 'HTTP',
		https: 'HTTPS',
		socks: 'SOCKS',
		ftp: 'FTP'
	};
	// The switches of the settings the system proxy turns on, or off, beside its proxies.
	const SWITCHES = [
		{
			key: 'bypass',
			id: 'system-proxy-bypass',
			label: 'systemProxy.bypass',
			help: 'systemProxy.bypassHelp'
		},
		{
			key: 'autoDetect',
			id: 'system-proxy-auto-detect',
			label: 'systemProxy.autoDetect',
			help: 'systemProxy.autoDetectHelp'
		},
		{
			key: 'exclusive',
			id: 'system-proxy-exclusive',
			label: 'systemProxy.exclusive',
			help: 'systemProxy.exclusiveHelp'
		}
	] as const;
	// The placeholders of the commands, which the help names as they are written.
	const PLACEHOLDERS = {
		address: '{address}',
		host: '{host}',
		port: '{port}',
		no_proxy: '{no_proxy}',
		pac: '{pac}'
	};
</script>

<SettingsForm
	section="system-proxy"
	{shown}
	title={t('settingsSection.systemProxy')}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
	bind:form={form.element}
>
	<div class="grid gap-6">
		<div class="grid items-start gap-4 sm:grid-cols-2">
			<Field
				id="system-proxy-protocols"
				changed={mods.protocols}
				onreset={() => reset('protocols')}
				label={t('systemProxy.protocols')}
				help={t('systemProxy.protocolsHelp')}
				error={form.errors.protocols ? t(form.errors.protocols) : null}
			>
				{#snippet children({ describedBy, invalid })}
					<div class="flex flex-wrap gap-4">
						{#each SYSTEM_PROXY_PROTOCOLS as protocol, index (protocol)}
							<label class="flex items-center gap-2 text-sm">
								<input
									id={index === 0 ? 'system-proxy-protocols' : undefined}
									type="checkbox"
									role="switch"
									class="switch"
									data-protocol={protocol}
									aria-describedby={describedBy}
									aria-invalid={invalid || undefined}
									bind:checked={form.draft.protocols[protocol]}
									onchange={() => (form.errors.protocols = undefined)}
								/>
								{LABELS[protocol]}
							</label>
						{/each}
					</div>
				{/snippet}
			</Field>
			<Field
				id="system-proxy-pac"
				changed={mods.pac}
				onreset={() => reset('pac')}
				label={t('systemProxy.pac')}
				help={t('systemProxy.pacHelp', PLACEHOLDERS)}
				error={form.errors.pac ? t(form.errors.pac) : null}
			>
				{#snippet children({ describedBy, invalid })}
					<input
						id="system-proxy-pac"
						class="input font-mono text-[13px]"
						type="text"
						placeholder="http://{'{address}'}/proxy.pac"
						bind:value={form.draft.pac}
						oninput={() => (form.errors.pac = undefined)}
						aria-invalid={invalid || undefined}
						aria-describedby={describedBy}
						spellcheck="false"
					/>
				{/snippet}
			</Field>
		</div>
		<div class="grid items-start gap-4 sm:grid-cols-3">
			{#each SWITCHES as item (item.key)}
				<Field
					id={item.id}
					changed={mods[item.key]}
					onreset={() => reset(item.key)}
					label={t(item.label)}
					help={t(item.help)}
				>
					{#snippet children({ describedBy })}
						<input
							id={item.id}
							type="checkbox"
							role="switch"
							class="switch"
							bind:checked={form.draft[item.key]}
							aria-describedby={describedBy}
						/>
					{/snippet}
				</Field>
			{/each}
		</div>
		<Field
			id={form.draft.commands.length
				? commandId(form.draft.commands[0].id, 'name')
				: 'system-proxy-command-add'}
			changed={mods.commands}
			onreset={() => reset('commands')}
			label={t('systemProxy.commands')}
			help={t('systemProxy.commandsHelp', PLACEHOLDERS)}
		>
			{#snippet children()}
				<ul class="grid gap-2" data-copy-commands>
					{#each form.draft.commands as command, index (command.id)}
						{@const error = commandError(command.id)}
						<li class="grid gap-1" data-copy-command>
							<div class="flex items-start gap-2">
								<input
									id={commandId(command.id, 'name')}
									class="input w-40 shrink-0 sm:w-48"
									type="text"
									placeholder={t('systemProxy.commandName')}
									aria-label={t('systemProxy.commandNameOf', { index: index + 1 })}
									aria-invalid={error?.name ? true : undefined}
									bind:value={command.name}
									oninput={() => clearCommandError(command.id, 'name')}
									spellcheck="false"
								/>
								<input
									id={commandId(command.id, 'command')}
									class="input min-w-0 flex-1 font-mono text-[13px]"
									type="text"
									placeholder={t('systemProxy.commandText')}
									aria-label={t('systemProxy.commandTextOf', {
										name: command.name.trim() || String(index + 1)
									})}
									aria-invalid={error?.command ? true : undefined}
									bind:value={command.command}
									oninput={() => clearCommandError(command.id, 'command')}
									spellcheck="false"
								/>
								<IconButton
									id="system-proxy-command-{command.id}-remove"
									label={t('systemProxy.commandRemove', {
										name: command.name.trim() || String(index + 1)
									})}
									onclick={() => void removeCommand(command.id)}
								>
									<IconTrash class="size-4" aria-hidden="true" />
								</IconButton>
							</div>
							{#if error?.name || error?.command}
								<p class="text-xs text-danger">
									{[error.name, error.command]
										.filter((key) => key !== undefined)
										.map((key) => t(key))
										.join(' ')}
								</p>
							{/if}
						</li>
					{:else}
						<li class="text-sm text-fg-subtle">{t('systemProxy.commandsNone')}</li>
					{/each}
				</ul>
				<div class="mt-3">
					<Button
						id="system-proxy-command-add"
						variant="secondary"
						onclick={() => void addCommand()}
					>
						<IconPlus class="size-4" aria-hidden="true" />
						{t('systemProxy.commandAdd')}
					</Button>
				</div>
			{/snippet}
		</Field>
	</div>
</SettingsForm>
