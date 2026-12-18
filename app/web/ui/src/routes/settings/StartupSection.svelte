<script lang="ts">
	import { configsApi } from '../../lib/api';
	import Banner from '../../lib/components/ui/Banner.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import type { StatusStartup } from '../../lib/types';
	import { createSectionForm } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// Whether JumpWay launches at startup: whether the OS service that launches it, a login item on
	// macOS and a system service on Linux and Windows, is installed. The tray's Launch at Startup
	// switches the same; saving installs or removes the service at once.
	interface Props {
		// What JumpWay tells of it; null where it does not, and it cannot be switched from here.
		stored: StatusStartup | null;
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, shown, dirty = $bindable(false) }: Props = $props();

	const form = createSectionForm({
		section: 'startup',
		draftFrom: () => ({ enabled: stored?.enabled ?? false }),
		snapshot: (draft: { enabled: boolean }) => String(draft.enabled),
		read: (draft) => ({ ok: true, body: draft.enabled }),
		put: (enabled) => configsApi.setStartup(enabled),
		ondirty: (value) => (dirty = value)
	});
</script>

{#if !stored?.supported}
	<section hidden={!shown} data-settings-panel="startup">
		<Banner kind="info" title={t('startupUnsupported')} message={null} />
	</section>
{:else}
	<SettingsForm
		section="startup"
		{shown}
		title={t('settingsSection.startup')}
		failure={form.failure}
		{dirty}
		saving={form.saving}
		onsave={() => void form.save()}
		bind:form={form.element}
		data-startup={stored.enabled ? 'enabled' : 'disabled'}
	>
		<Field id="startup-enabled" label={t('startupEnabled')} hint={t('startupEnabledHint')}>
			{#snippet children({ describedBy })}
				<input
					id="startup-enabled"
					type="checkbox"
					role="switch"
					class="switch"
					bind:checked={form.draft.enabled}
					aria-describedby={describedBy}
				/>
			{/snippet}
		</Field>
	</SettingsForm>
{/if}
