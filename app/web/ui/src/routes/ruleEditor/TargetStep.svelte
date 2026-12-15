<script lang="ts">
	import { busy } from '../../lib/busy.svelte';
	import VirtualPeers from '../../lib/components/rules/VirtualPeers.svelte';
	import BandTitle from '../../lib/components/ui/BandTitle.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { emptyDraft, type DraftErrors, type RuleDraft } from '../../lib/ruleEditor';
	import type { Rule } from '../../lib/types';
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
		<div class="mt-4 grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
			<Field
				id="target-host"
				label={t('targetHost')}
				hint={t('onExitNode')}
				changed={target.host !== DEFAULTS.host}
				onreset={() => (target.host = DEFAULTS.host)}
			>
				{#snippet children({ describedBy })}
					<input
						id="target-host"
						class="input font-mono text-[13px]"
						type="text"
						bind:value={target.host}
						placeholder="127.0.0.1"
						aria-describedby={describedBy}
						spellcheck="false"
					/>
				{/snippet}
			</Field>
			<Field
				id="target-port"
				label={t('targetPort')}
				error={errors.targetPort ? t(errors.targetPort) : null}
			>
				{#snippet children({ describedBy, invalid })}
					<input
						id="target-port"
						class="input font-mono text-[13px]"
						type="text"
						inputmode="numeric"
						bind:value={target.port}
						oninput={() => (errors.targetPort = undefined)}
						required
						aria-invalid={invalid || undefined}
						aria-describedby={describedBy}
					/>
				{/snippet}
			</Field>
		</div>
	{/if}
</fieldset>
