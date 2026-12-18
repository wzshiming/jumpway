<script lang="ts">
	import { configsApi } from '../../lib/api';
	import { isLanguage, LANGUAGES, t, type Language } from '../../lib/i18n.svelte';
	import { language, storedChoice, type LanguageChoice } from '../../lib/language.svelte';
	import type { StatusLanguage } from '../../lib/types';
	import { createSectionForm } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// The language of the tray menu and of the web UI, which JumpWay keeps in its config: the
	// system's, or one of its own. Saving shows it here at once; the tray rebuilds its menu in it.
	interface Props {
		// What JumpWay tells of its language; null where it does not, and the choice is this page's.
		stored: StatusLanguage | null;
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, shown, dirty = $bindable(false) }: Props = $props();

	const NAMES: Record<Language, 'english' | 'chinese'> = { en: 'english', zh: 'chinese' };

	const system = $derived(isLanguage(stored?.system) ? stored.system : null);
	const choices = $derived<LanguageChoice[]>(stored ? ['system', ...LANGUAGES] : [...LANGUAGES]);

	const form = createSectionForm({
		section: 'language',
		draftFrom: () => ({ choice: storedChoice(stored) }),
		snapshot: (draft: { choice: LanguageChoice }) => draft.choice,
		read: (draft) => ({ ok: true, body: draft.choice }),
		put: async (choice) => {
			if (stored) await configsApi.selectLanguage(choice === 'system' ? '' : choice);
		},
		saved: (choice) => language.saved(choice, system),
		ondirty: (value) => (dirty = value)
	});
</script>

<SettingsForm
	section="language"
	{shown}
	title={t('language')}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
	bind:form={form.element}
>
	<div role="radiogroup" aria-label={t('language')} class="grid gap-3 sm:grid-cols-3">
		{#each choices as choice (choice)}
			<label class="choice-card" data-language-option={choice}>
				<input
					type="radio"
					name="language"
					value={choice}
					bind:group={form.draft.choice}
					aria-labelledby="language-{choice}-label"
					aria-describedby={choice === 'system' && system ? 'language-system-hint' : undefined}
				/>
				<span class="min-w-0">
					{#if choice === 'system'}
						<span id="language-system-label" class="block text-sm font-medium text-fg">
							{t('languageFollowSystem')}
						</span>
						{#if system}
							<span id="language-system-hint" class="mt-0.5 block text-xs text-fg-muted">
								{t('languageSystemIs', { language: t(NAMES[system]) })}
							</span>
						{/if}
					{:else}
						<span
							id="language-{choice}-label"
							class="block text-sm font-medium text-fg"
							lang={choice === 'zh' ? 'zh-CN' : 'en'}
						>
							{t(NAMES[choice])}
						</span>
					{/if}
				</span>
			</label>
		{/each}
	</div>
</SettingsForm>
