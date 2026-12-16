<script lang="ts">
	import { untrack } from 'svelte';
	import { errorMessage, privilegedApi } from '../../lib/api';
	import { busy } from '../../lib/busy.svelte';
	import Banner from '../../lib/components/ui/Banner.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import StatusChip, { type ChipState } from '../../lib/components/ui/StatusChip.svelte';
	import { confirm } from '../../lib/confirm';
	import { t } from '../../lib/i18n.svelte';
	import { toasts } from '../../lib/toast.svelte';
	import type { PrivilegedStatus } from '../../lib/types';
	import { runWrite, writeFailure, type WriteFailure } from '../../lib/write';
	import SettingsForm from './SettingsForm.svelte';

	// The privileged service, which keeps the administrator authorization of the TUN and TPROXY
	// entries: whether it is installed and runs, and whether JumpWay keeps it installed. Saving the
	// setting off uninstalls it, on installs it; either may put up the administrator prompt.
	interface Props {
		stored: PrivilegedStatus;
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, shown, dirty = $bindable(false) }: Props = $props();

	let current = $state.raw<PrivilegedStatus>(untrack(() => stored));
	let keep = $state(untrack(() => stored.keep));
	let saving = $state(false);
	let failure = $state<WriteFailure | null>(null);

	$effect.pre(() => {
		dirty = keep !== current.keep;
	});

	const chip = $derived<{ state: ChipState; label: string }>(
		!current.installed
			? { state: 'disabled', label: t('privilegedNotInstalled') }
			: current.listening
				? { state: 'running', label: t('privilegedListening') }
				: { state: 'stopped', label: t('privilegedNotListening') }
	);

	async function save() {
		if (busy.value) return;
		if (!keep && current.installed) {
			const sure = await confirm({
				title: t('privilegedRemoveTitle'),
				message: t('privilegedRemoveMessage'),
				confirmLabel: t('privilegedRemove'),
				danger: true
			});
			if (!sure) return;
		}
		failure = null;
		saving = true;
		const wasInstalled = current.installed;
		let updated = current;
		const result = await runWrite(async () => {
			updated = await busy.run(() => privilegedApi.update(keep));
		});
		saving = false;
		if (result.kind === 'failed') {
			failure = writeFailure(result.reason);
			return;
		}
		if (result.kind === 'saved') {
			// The setting is saved; the service did not follow it.
			toasts.warning(errorMessage(result.reason));
			current = { ...current, keep };
			void refresh();
			return;
		}
		current = updated;
		keep = current.keep;
		if (wasInstalled && !current.installed) toasts.success(t('privilegedRemoved'));
		else if (!wasInstalled && current.installed) toasts.success(t('privilegedInstalled'));
		else toasts.success(t('saved'));
	}

	async function refresh() {
		try {
			current = await privilegedApi.get();
		} catch {
			// The status shown stays the last one known.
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
		{failure}
		{dirty}
		{saving}
		onsave={() => void save()}
		data-privileged={current.installed ? 'installed' : 'absent'}
	>
		{#if current.elevated}
			<p class="mb-3 text-xs text-fg-muted" data-privileged-elevated>{t('privilegedElevated')}</p>
		{/if}
		<div class="mb-4 flex items-center gap-2">
			<span class="text-sm font-medium">{t('privilegedService')}</span>
			<StatusChip state={chip.state} label={chip.label} />
		</div>
		<Field id="privileged-keep" label={t('privilegedKeep')} hint={t('privilegedKeepHint')}>
			{#snippet children({ describedBy })}
				<input
					id="privileged-keep"
					type="checkbox"
					role="switch"
					class="switch"
					bind:checked={keep}
					aria-describedby={describedBy}
				/>
			{/snippet}
		</Field>
	</SettingsForm>
{/if}
