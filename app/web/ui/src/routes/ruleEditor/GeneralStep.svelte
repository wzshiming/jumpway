<script lang="ts">
	import { busy } from '../../lib/busy.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import type { DraftErrors, RuleDraft } from '../../lib/ruleEditor';

	// The rule's name, whether it runs, and what kind of rule it is: the choice the later steps
	// follow.
	interface Props {
		draft: RuleDraft;
		errors: DraftErrors;
	}

	let { draft = $bindable(), errors = $bindable() }: Props = $props();

	const MODES = [
		{ value: 'proxy', label: 'proxy', hint: 'ruleKind.proxyHint' },
		{ value: 'forward', label: 'portForward', hint: 'ruleKind.forwardHint' }
	] as const;
</script>

<fieldset class="band pt-0" disabled={busy.value}>
	<legend class="band-title">{t('general')}</legend>
	<div class="grid items-end gap-4 sm:grid-cols-[minmax(0,1fr)_auto]">
		<Field id="rule-name" label={t('rule')} error={errors.name ? t(errors.name) : null}>
			{#snippet children({ describedBy, invalid })}
				<input
					id="rule-name"
					class="input"
					type="text"
					bind:value={draft.name}
					oninput={() => (errors.name = undefined)}
					required
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
					spellcheck="false"
				/>
			{/snippet}
		</Field>
		<label class="inline-flex h-8 items-center gap-2 text-sm">
			<input type="checkbox" role="switch" class="switch" bind:checked={draft.enabled} />
			{t('enabled')}
		</label>
	</div>
	<fieldset class="mt-5">
		<legend class="field-label">{t('ruleKind')}</legend>
		<div class="grid gap-3 sm:grid-cols-2">
			{#each MODES as option (option.value)}
				<label class="choice-card" data-mode-option={option.value}>
					<input
						type="radio"
						name="mode"
						value={option.value}
						bind:group={draft.mode}
						aria-labelledby="mode-{option.value}-label"
						aria-describedby="mode-{option.value}-hint"
					/>
					<span class="min-w-0">
						<span id="mode-{option.value}-label" class="block text-sm font-medium text-fg">
							{t(option.label)}
						</span>
						<span id="mode-{option.value}-hint" class="mt-0.5 block text-xs text-fg-muted">
							{t(option.hint)}
						</span>
					</span>
				</label>
			{/each}
		</div>
	</fieldset>
</fieldset>
