<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { privilegedApi } from '../../lib/api';
	import Banner from '../../lib/components/ui/Banner.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import StatusChip, { type ChipState } from '../../lib/components/ui/StatusChip.svelte';
	import { confirm } from '../../lib/confirm';
	import { t } from '../../lib/i18n.svelte';
	import { LatestRequest } from '../../lib/loader.svelte';
	import { toasts } from '../../lib/toast.svelte';
	import type { PrivilegedStatus } from '../../lib/types';
	import { writeConfig, writeFailure } from '../../lib/write';
	import { createSectionForm } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// The privileged service, which runs the transparent proxy: whether it is installed and ready.
	// Saving the switch off uninstalls it, on installs it; either may put up the administrator prompt.
	interface Props {
		stored: PrivilegedStatus;
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, shown, dirty = $bindable(false) }: Props = $props();

	let current = $state.raw<PrivilegedStatus>(untrack(() => stored));
	// A status read after a save; a later save, or leaving, makes its answer stale.
	const reading = new LatestRequest();
	onMount(() => () => reading.abort());

	const form = createSectionForm({
		section: 'authorization',
		draftFrom: () => ({ installed: stored.installed }),
		snapshot: (draft) => String(draft.installed),
		read: (draft) => ({ ok: true, body: draft.installed }),
		write: async (installed, { setSaving, setFailure, rebaseline }) => {
			if (!installed && current.installed) {
				const sure = await confirm({
					title: t('privilegedRemoveTitle'),
					message: t('privilegedRemoveMessage'),
					confirmLabel: t('privilegedRemove'),
					danger: true
				});
				if (!sure) return;
			}
			setFailure(null);
			reading.abort();
			const wasInstalled = current.installed;
			let updated = current;
			setSaving(true);
			const result = await writeConfig(async () => {
				updated = await privilegedApi.update(installed);
			});
			setSaving(false);
			if (result.kind === 'failed') {
				setFailure(writeFailure(result.reason));
				void refresh();
				return;
			}
			current = updated;
			form.draft = { installed: updated.installed };
			rebaseline();
			if (wasInstalled && !current.installed) toasts.success(t('privilegedRemoved'));
			else if (!wasInstalled && current.installed) toasts.success(t('privilegedInstalled'));
			else toasts.success(t('saved'));
		},
		ondirty: (value) => (dirty = value)
	});

	const chip = $derived<{ state: ChipState; label: string }>(
		!current.installed
			? { state: 'disabled', label: t('privilegedNotInstalled') }
			: current.listening
				? { state: 'running', label: t('privilegedListening') }
				: { state: 'stopped', label: t('privilegedNotListening') }
	);

	async function refresh() {
		const request = reading.start();
		try {
			const answer = await privilegedApi.get(request.signal);
			if (request.current()) current = answer;
		} catch {
			// The status shown stays the last one known.
		} finally {
			request.finish();
		}
	}
</script>

{#if !current.supported}
	<section hidden={!shown} data-settings-panel="authorization">
		<Banner kind="info" title={t('privilegedUnsupported')} message={null} />
	</section>
{:else}
	<SettingsForm
		section="authorization"
		{shown}
		title={t('privilegedService')}
		failure={form.failure}
		{dirty}
		saving={form.saving}
		onsave={() => void form.save()}
		bind:form={form.element}
		data-privileged={current.installed ? 'installed' : 'absent'}
	>
		{#if current.elevated}
			<p class="mb-3 text-xs text-fg-muted" data-privileged-elevated>{t('privilegedElevated')}</p>
		{/if}
		<div class="mb-4 flex items-center gap-2">
			<span class="text-sm font-medium">{t('privilegedService')}</span>
			<StatusChip state={chip.state} label={chip.label} />
		</div>
		<Field
			id="privileged-installed"
			label={t('privilegedInstall')}
			hint={t('privilegedInstallHint')}
		>
			{#snippet children({ describedBy })}
				<input
					id="privileged-installed"
					type="checkbox"
					role="switch"
					class="switch"
					bind:checked={form.draft.installed}
					aria-describedby={describedBy}
				/>
			{/snippet}
		</Field>
	</SettingsForm>
{/if}
