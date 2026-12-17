<script lang="ts">
	import { openInitially } from '../../lib/actions/openInitially';
	import { busy } from '../../lib/busy.svelte';
	import HopEditor from '../../lib/components/rules/HopEditor.svelte';
	import ListenProtocols from '../../lib/components/rules/ListenProtocols.svelte';
	import VirtualPeers from '../../lib/components/rules/VirtualPeers.svelte';
	import BandTitle from '../../lib/components/ui/BandTitle.svelte';
	import HelpTip from '../../lib/components/ui/HelpTip.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { LISTEN_ROLES } from '../../lib/rule';
	import { emptyDraft, type DraftErrors, type RuleDraft } from '../../lib/ruleEditor';
	import type { Rule } from '../../lib/types';
	import EndpointFields from './EndpointFields.svelte';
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
		<EndpointFields
			id="listen"
			bind:host={listen.host}
			bind:port={listen.port}
			hostLabel={t('host')}
			hostHint={t('listenHostHint')}
			portLabel={t('port')}
			hostDefault={DEFAULTS.host}
			portDefault={DEFAULTS.port}
			portError={errors.listenPort
				? t(errors.listenPort, { name: errors.listenAddressOwner ?? '' })
				: null}
			clearPortError={() => (errors.listenPort = undefined)}
		/>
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
