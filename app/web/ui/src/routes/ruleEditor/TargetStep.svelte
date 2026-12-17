<script lang="ts">
	import { busy } from '../../lib/busy.svelte';
	import VirtualPeers from '../../lib/components/rules/VirtualPeers.svelte';
	import BandTitle from '../../lib/components/ui/BandTitle.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { emptyDraft, type DraftErrors, type RuleDraft } from '../../lib/ruleEditor';
	import type { Rule } from '../../lib/types';
	import EndpointFields from './EndpointFields.svelte';
	import EndpointKindSwitch from './EndpointKindSwitch.svelte';
	import VirtualChannelField from './VirtualChannelField.svelte';

	// Where a port forward delivers: an address the exit node reaches, or a virtual channel.
	interface Props {
		target: RuleDraft['target'];
		errors: DraftErrors;
		// All rules, for the channel's peers; null while unknown.
		rules: readonly Rule[] | null;
		// The rule being edited, left out of its own peers.
		self: string;
		channels: readonly string[];
	}

	let { target = $bindable(), errors = $bindable(), rules, self, channels }: Props = $props();

	// What a new rule starts with: the values the fields' reset buttons put back.
	const DEFAULTS = emptyDraft().target;
</script>

<fieldset
	class="band"
	disabled={busy.value}
	aria-labelledby="target-heading"
	aria-describedby="target-heading-help"
	data-forward-target
>
	<BandTitle id="target-heading" title={t('forwardTarget')} help={t('forwardTargetHint')} />
	<EndpointKindSwitch name="target-kind" bind:value={target.kind} addressLabel={t('address')} />
	{#if target.kind === 'virtual'}
		<div class="mt-4">
			<VirtualChannelField
				id="target-virtual"
				bind:value={target.virtual}
				hint={t('targetVirtualHint')}
				error={errors.targetVirtual ? t(errors.targetVirtual) : null}
				{channels}
				oninput={() => (errors.targetVirtual = undefined)}
			/>
			<VirtualPeers side="forward" channel={target.virtual} {rules} {self} />
		</div>
	{:else}
		<EndpointFields
			id="target"
			bind:host={target.host}
			bind:port={target.port}
			hostLabel={t('targetHost')}
			hostHint={t('onExitNode')}
			portLabel={t('targetPort')}
			hostDefault={DEFAULTS.host}
			portError={errors.targetPort ? t(errors.targetPort) : null}
			clearPortError={() => (errors.targetPort = undefined)}
		/>
	{/if}
</fieldset>
