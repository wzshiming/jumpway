<script lang="ts">
	import { openInitially } from '../../lib/actions/openInitially';
	import { busy } from '../../lib/busy.svelte';
	import HopEditor from '../../lib/components/rules/HopEditor.svelte';
	import ListenProtocols from '../../lib/components/rules/ListenProtocols.svelte';
	import VirtualPeers from '../../lib/components/rules/VirtualPeers.svelte';
	import BandTitle from '../../lib/components/ui/BandTitle.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import HelpTip from '../../lib/components/ui/HelpTip.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { LISTEN_ROLES } from '../../lib/rule';
	import { emptyDraft, type DraftErrors, type RuleDraft } from '../../lib/ruleEditor';
	import type { Rule } from '../../lib/types';
	import EndpointKindSwitch from './EndpointKindSwitch.svelte';
	import VirtualChannelField from './VirtualChannelField.svelte';

	// Where connections come in: a port of this machine or a virtual channel; a proxy also takes
	// its protocols and credentials here, and a port can be opened on a remote host instead.
	interface Props {
		listen: RuleDraft['listen'];
		errors: DraftErrors;
		// A port forward takes no protocols or credentials.
		forwarding: boolean;
		// All rules, for the channel's peers; null while unknown.
		rules: readonly Rule[] | null;
		// The rule being edited, left out of its own peers.
		self: string;
		channels: readonly string[];
		build: (current: string) => Promise<string | null>;
	}

	let {
		listen = $bindable(),
		errors = $bindable(),
		forwarding,
		rules,
		self,
		channels,
		build
	}: Props = $props();

	// What a new rule starts with: the values the fields' reset buttons put back.
	const DEFAULTS = emptyDraft().listen;
	const virtual = $derived(listen.kind === 'virtual');
</script>

<fieldset
	class="band"
	disabled={busy.value}
	aria-labelledby="entry-heading"
	aria-describedby="entry-heading-help"
>
	<BandTitle id="entry-heading" title={t('entry')} help={t('entryHint')} />
	<EndpointKindSwitch
		name="listen-kind"
		bind:value={listen.kind}
		addressLabel={t('listenOnPort')}
	/>
	{#if virtual}
		<div class="mt-4">
			<VirtualChannelField
				id="listen-virtual"
				bind:value={listen.virtual}
				hint={t('listenVirtualHint')}
				error={errors.listenVirtual
					? t(errors.listenVirtual, { name: errors.listenAddressOwner ?? '' })
					: null}
				{channels}
				oninput={() => (errors.listenVirtual = undefined)}
			/>
			<VirtualPeers side="listen" channel={listen.virtual} {rules} {self} />
		</div>
	{:else}
		<div class="mt-4 grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
			<Field
				id="listen-host"
				label={t('host')}
				hint={t('listenHostHint')}
				changed={listen.host !== DEFAULTS.host}
				onreset={() => (listen.host = DEFAULTS.host)}
			>
				{#snippet children({ describedBy })}
					<input
						id="listen-host"
						class="input font-mono text-[13px]"
						type="text"
						bind:value={listen.host}
						placeholder="127.0.0.1"
						aria-describedby={describedBy}
						spellcheck="false"
					/>
				{/snippet}
			</Field>
			<Field
				id="listen-port"
				label={t('port')}
				changed={listen.port.trim() !== DEFAULTS.port}
				onreset={() => {
					listen.port = DEFAULTS.port;
					errors.listenPort = undefined;
				}}
				error={errors.listenPort
					? t(errors.listenPort, { name: errors.listenAddressOwner ?? '' })
					: null}
			>
				{#snippet children({ describedBy, invalid })}
					<input
						id="listen-port"
						class="input font-mono text-[13px]"
						type="text"
						inputmode="numeric"
						bind:value={listen.port}
						oninput={() => (errors.listenPort = undefined)}
						required
						aria-invalid={invalid || undefined}
						aria-describedby={describedBy}
					/>
				{/snippet}
			</Field>
		</div>
	{/if}
	{#if forwarding}
		<p class="mt-3 text-xs text-fg-muted">{t('credentialsProxyOnly')}</p>
	{:else}
		<ListenProtocols bind:listen bind:errors />
	{/if}
	{#if !virtual}
		<details class="advanced mt-5" use:openInitially={listen.way.length > 0}>
			<summary>
				{t('remoteListen')}
				<HelpTip concept={t('remoteListen')} text={t('listenThroughHint')} />
			</summary>
			<div class="mt-3">
				<h3 class="sr-only">{t('listenThrough')}</h3>
				<HopEditor
					bind:hops={listen.way}
					bind:errors
					idPrefix="listen"
					roles={LISTEN_ROLES}
					hint="listenThroughHint"
					{build}
				/>
			</div>
		</details>
	{/if}
</fieldset>
