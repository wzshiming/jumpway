<script lang="ts">
	import { untrack } from 'svelte';
	import { configsApi } from '../../lib/api';
	import { t } from '../../lib/i18n.svelte';
	import {
		changedSwitches,
		optionMessages,
		optionSets,
		compatibilitySwitches,
		type CompatibilitySwitches
	} from '../../lib/compatibility';
	import type { CompatibilityOption } from '../../lib/types';
	import { createSectionForm } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// The compatibility options, a switch each: an enabled option lets TUN and TPROXY coexist with
	// its program, such as Tailscale. Saving names only the switches that changed.
	interface Props {
		stored: CompatibilityOption[];
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, shown, dirty = $bindable(false) }: Props = $props();

	// The switches last saved, or loaded, which a save sends the changes from.
	let saved = $state.raw<CompatibilitySwitches>(untrack(() => compatibilitySwitches(stored)));

	const form = createSectionForm({
		section: 'compatibility',
		draftFrom: () => ({ ...saved }),
		snapshot: (draft: CompatibilitySwitches) => JSON.stringify(changedSwitches(saved, draft)),
		read: (draft) => ({ ok: true, body: changedSwitches(saved, draft) }),
		put: (body) => configsApi.updateCompatibility(body),
		saved: (_body, draft) => (saved = { ...draft }),
		ondirty: (value) => (dirty = value)
	});
</script>

<SettingsForm
	section="compatibility"
	{shown}
	title={t('compatibilityOptions')}
	help={t('compatibilityIntro')}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
>
	{#if stored.length === 0}
		<p class="text-sm text-fg-muted">{t('compatibilityNone')}</p>
	{:else}
		<ul class="grid gap-4">
			{#each stored as option (option.name)}
				{@const messages = optionMessages(option.name)}
				{@const id = 'compatibility-' + option.name}
				{@const sets = optionSets(option)}
				<li class="flex items-start gap-3" data-option={option.name}>
					<input
						{id}
						type="checkbox"
						role="switch"
						class="switch mt-0.5 shrink-0"
						bind:checked={form.draft[option.name]}
						aria-describedby={id + '-help'}
					/>
					<div class="min-w-0">
						<label for={id} class="text-sm font-medium">
							{messages ? t(messages.label) : option.name}
						</label>
						<span class="ml-1 text-xs text-fg-muted">
							{option.default ? t('compatibilityDefaultOn') : t('compatibilityDefaultOff')}
						</span>
						<div id={id + '-help'} class="mt-1 grid gap-0.5 text-xs text-fg-muted">
							{#if messages}
								<p>{t(messages.help)}</p>
							{/if}
							{#if option.tun_rules?.length}
								<p>
									{t('compatibilityTUNRules', { rules: option.tun_rules.join(', ') })}
								</p>
							{/if}
							{#if option.tproxy_rules?.length}
								<p>
									{t('compatibilityTPROXYRules', { rules: option.tproxy_rules.join(', ') })}
								</p>
							{/if}
							{#if sets}
								<p>{t('compatibilitySets', { sets })}</p>
							{/if}
							{#if option.tunnel}
								<p>{t('compatibilityTunnel')}</p>
							{/if}
						</div>
					</div>
				</li>
			{/each}
		</ul>
	{/if}
</SettingsForm>
