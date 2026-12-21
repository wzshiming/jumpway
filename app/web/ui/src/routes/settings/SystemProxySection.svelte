<script lang="ts">
	import { tick } from 'svelte';
	import IconTriangleAlert from '~icons/lucide/triangle-alert';
	import IconPlus from '~icons/lucide/plus';
	import IconTrash from '~icons/lucide/trash-2';
	import { configsApi } from '../../lib/api';
	import Button from '../../lib/components/ui/Button.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import IconButton from '../../lib/components/ui/IconButton.svelte';
	import CopyButton from '../../lib/components/inspect/CopyButton.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { list } from '../../lib/list';
	import { settingsRoute } from '../../lib/routes';
	import { status } from '../../lib/status.svelte';
	import {
		commandDraft,
		COPY_PLACEHOLDERS,
		insertText,
		unknownPlaceholders,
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
	const PLACEHOLDERS = Object.fromEntries(COPY_PLACEHOLDERS.map((name) => [name, `{${name}}`]));

	// The command field a placeholder goes into: the one last focused, else the last one.
	let lastCommand = $state<number | null>(null);
	async function insertPlaceholder(placeholder: string) {
		const command =
			form.draft.commands.find((item) => item.id === lastCommand) ?? form.draft.commands.at(-1);
		if (!command) return;
		const field = document.getElementById(commandId(command.id, 'command')) as HTMLTextAreaElement;
		const focused = command.id === lastCommand && field;
		const start = focused ? field.selectionStart : command.command.length;
		const end = focused ? field.selectionEnd : command.command.length;
		const inserted = insertText(command.command, start, end, placeholder);
		command.command = inserted.text;
		clearCommandError(command.id, 'command');
		await tick();
		field?.focus();
		field?.setSelectionRange(inserted.caret, inserted.caret);
	}

	// A command field grows with its text, as wide as the row lets it be.
	function autosize(node: HTMLTextAreaElement, _value: string) {
		const fit = () => {
			if (!node.offsetWidth) return;
			node.style.height = 'auto';
			node.style.height = `${node.scrollHeight + node.offsetHeight - node.clientHeight}px`;
		};
		const observer = typeof ResizeObserver === 'function' ? new ResizeObserver(fit) : null;
		observer?.observe(node);
		fit();
		return { update: fit, destroy: () => observer?.disconnect() };
	}

	// The local HTTP proxy rules the preview can expand the commands for; empty leaves the server to
	// take the system proxy's, else the first.
	const localRules = $derived(list(status.data?.modes?.system_proxy.rules).join('\n'));
	let previewRule = $state('');
	// What each command copies, by the id of its item, and the rule it is for: '' for none, null
	// before the first answer.
	let previews = $state<Record<number, string>>({});
	let previewed = $state<string | null>(null);
	$effect(() => {
		if (!shown) return;
		const items = form.draft.commands
			.filter((item) => item.command.trim())
			.map((item) => ({ id: item.id, name: item.name, command: item.command }));
		const pac = form.draft.pac.trim();
		const rule = localRules.split('\n').includes(previewRule) ? previewRule : '';
		const controller = new AbortController();
		const timer = setTimeout(async () => {
			try {
				const result = await configsApi.copyCommands(
					{
						pac: pac || undefined,
						copy_commands: items.map(({ name, command }) => ({ name, command }))
					},
					rule,
					controller.signal
				);
				const expanded = list(result.commands);
				previews = items.length
					? Object.fromEntries(
							items.map((item, index) => [item.id, expanded[index]?.command ?? ''])
						)
					: {};
				previewed = result.rule ?? '';
			} catch {
				// Aborted for a newer draft, or the server is away: the preview stays as it was.
			}
		}, 250);
		return () => {
			clearTimeout(timer);
			controller.abort();
		};
	});

	// On Linux the desktop takes one of the proxies, the PAC and the automatic detection, the proxies
	// first, and the form always sets a proxy.
	const linuxPrecedence = $derived(
		status.data?.os === 'linux' && (form.draft.pac.trim() !== '' || form.draft.autoDetect)
	);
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
						{#if item.key === 'bypass'}
							<a
								href={settingsRoute('no-proxy')}
								class="mt-2 block text-xs text-link hover:underline"
								data-no-proxy-link>{t('systemProxy.bypassLink')}</a
							>
						{/if}
					{/snippet}
				</Field>
			{/each}
		</div>
		{#if linuxPrecedence}
			<p
				class="-mt-3 flex items-start gap-2 rounded-md border border-warning/40 bg-warning-soft px-3 py-2 text-xs"
				data-linux-precedence
			>
				<IconTriangleAlert class="mt-0.5 size-3.5 shrink-0 text-warning" aria-hidden="true" />
				{t('systemProxy.linuxPrecedence')}
			</p>
		{/if}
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
				<div class="mb-3 flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-fg-muted">
					<div class="flex flex-wrap items-center gap-1.5" data-placeholders>
						<span>{t('systemProxy.insert')}</span>
						{#each COPY_PLACEHOLDERS as name (name)}
							<button
								type="button"
								class="rounded border border-line bg-surface-2 px-1.5 py-0.5 font-mono text-fg-muted hover:border-accent hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:opacity-50"
								aria-label={t('systemProxy.insertPlaceholder', { placeholder: PLACEHOLDERS[name] })}
								disabled={!form.draft.commands.length}
								data-placeholder={name}
								onmousedown={(event) => event.preventDefault()}
								onclick={() => void insertPlaceholder(PLACEHOLDERS[name])}
								>{PLACEHOLDERS[name]}</button
							>
						{/each}
					</div>
					{#if localRules.includes('\n')}
						<label class="ml-auto flex items-center gap-2">
							{t('systemProxy.previewRule')}
							<select
								id="system-proxy-preview-rule"
								class="input h-7 w-auto py-0 text-xs"
								value={previewed ?? ''}
								onchange={(event) => (previewRule = event.currentTarget.value)}
							>
								{#each localRules.split('\n') as rule (rule)}
									<option value={rule}>{rule}</option>
								{/each}
							</select>
						</label>
					{/if}
				</div>
				{#if previewed === ''}
					<p class="mb-3 text-xs text-fg-subtle" data-preview-none>
						{t('systemProxy.previewNone')}
					</p>
				{/if}
				<ul class="grid gap-3" data-copy-commands>
					{#each form.draft.commands as command, index (command.id)}
						{@const error = commandError(command.id)}
						{@const unknown = unknownPlaceholders(command.command)}
						{@const preview = command.command.trim() ? previews[command.id] : undefined}
						{@const label = command.name.trim() || String(index + 1)}
						<li
							class="grid grid-cols-[minmax(0,1fr)_auto] gap-x-2 gap-y-1 sm:grid-cols-[12rem_minmax(0,1fr)_auto]"
							data-copy-command
						>
							<input
								id={commandId(command.id, 'name')}
								class="input col-span-2 sm:col-span-1"
								type="text"
								placeholder={t('systemProxy.commandName')}
								aria-label={t('systemProxy.commandNameOf', { index: index + 1 })}
								aria-invalid={error?.name ? true : undefined}
								bind:value={command.name}
								oninput={() => clearCommandError(command.id, 'name')}
								spellcheck="false"
							/>
							<textarea
								id={commandId(command.id, 'command')}
								class="input min-h-0 resize-none overflow-hidden font-mono text-[13px] leading-5"
								rows="1"
								placeholder={t('systemProxy.commandText')}
								aria-label={t('systemProxy.commandTextOf', { name: label })}
								aria-invalid={error?.command ? true : undefined}
								bind:value={command.command}
								use:autosize={command.command}
								onfocus={() => (lastCommand = command.id)}
								oninput={() => clearCommandError(command.id, 'command')}
								spellcheck="false"></textarea>
							<IconButton
								id="system-proxy-command-{command.id}-remove"
								label={t('systemProxy.commandRemove', { name: label })}
								onclick={() => void removeCommand(command.id)}
							>
								<IconTrash class="size-4" aria-hidden="true" />
							</IconButton>
							{#if error?.name || error?.command}
								<p class="col-span-2 text-xs text-danger sm:col-start-2 sm:col-end-4">
									{[error.name, error.command]
										.filter((key) => key !== undefined)
										.map((key) => t(key))
										.join(' ')}
								</p>
							{/if}
							{#if unknown.length}
								<p
									class="col-span-2 text-xs text-warning sm:col-start-2 sm:col-end-4"
									data-unknown-placeholders
								>
									{t('systemProxy.unknownPlaceholders', { names: unknown.join(' ') })}
								</p>
							{/if}
							{#if preview}
								<div
									class="col-span-2 flex items-start gap-1 rounded-md bg-surface-2 py-1 pr-1 pl-2 sm:col-start-2 sm:col-end-4"
									data-copy-preview
								>
									<code
										class="min-w-0 flex-1 py-0.5 font-mono text-xs [overflow-wrap:anywhere] whitespace-pre-wrap text-fg-muted"
										aria-label={t('systemProxy.previewOf', { name: label })}>{preview}</code
									>
									<CopyButton value={preview} />
								</div>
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
