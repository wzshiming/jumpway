<script lang="ts">
	import { configsApi } from '../../lib/api';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import {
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
		id="system-proxy-commands"
		changed={mods.commands}
		onreset={() => reset('commands')}
		label={t('systemProxy.commands')}
		help={t('systemProxy.commandsHelp', PLACEHOLDERS)}
		error={form.errors.commands ? t(form.errors.commands) : null}
	>
		{#snippet children({ describedBy, invalid })}
			<textarea
				id="system-proxy-commands"
				class="textarea font-mono text-[13px]"
				rows="8"
				wrap="off"
				bind:value={form.draft.commands}
				oninput={() => (form.errors.commands = undefined)}
				aria-invalid={invalid || undefined}
				aria-describedby={describedBy}
				spellcheck="false"></textarea>
		{/snippet}
	</Field>
</SettingsForm>
