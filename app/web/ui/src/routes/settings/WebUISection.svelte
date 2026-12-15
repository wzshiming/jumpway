<script lang="ts">
	import { ApiError, configsApi, errorMessage } from '../../lib/api';
	import { busy } from '../../lib/busy.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { moved } from '../../lib/moved.svelte';
	import { DEFAULT_WEB_UI, parsePort, reachableAddress, writeFailure } from '../../lib/settings';
	import { toasts } from '../../lib/toast.svelte';
	import type { Address } from '../../lib/types';
	import { createSectionForm, type SectionRead } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// Where this page and the REST API listen. Saving another address moves the page there.
	interface Props {
		stored: Address;
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, shown, dirty = $bindable(false) }: Props = $props();

	interface AddressDraft {
		host: string;
		port: string;
	}

	const snapshot = (draft: AddressDraft) =>
		JSON.stringify({ host: draft.host.trim(), port: draft.port.trim() });

	const form = createSectionForm({
		section: 'web-ui',
		draftFrom: (): AddressDraft => ({ host: stored.host ?? '', port: String(stored.port ?? 0) }),
		snapshot,
		read: (draft): SectionRead<Address, { port?: boolean }> => {
			const port = parsePort(draft.port);
			return port === null
				? { ok: false, errors: { port: true } }
				: { ok: true, body: { host: draft.host.trim(), port } };
		},
		// A move of the listener may leave this page unanswered: the moved notice follows it.
		write: async (body, { setSaving, setFailure, rebaseline }) => {
			setFailure(null);
			const candidate = reachableAddress(body, location.hostname);
			moved.beginWrite();
			let applied = true;
			setSaving(true);
			try {
				await busy.run(() => configsApi.updateWebUI(body));
			} catch (reason) {
				setSaving(false);
				if (reason instanceof ApiError && reason.unreachable) {
					if (!moved.uncertain(candidate)) setFailure(writeFailure(reason));
					return;
				}
				if (!(reason instanceof ApiError && reason.saved)) {
					setFailure(writeFailure(reason));
					return;
				}
				applied = false;
				toasts.warning(errorMessage(reason));
			}
			setSaving(false);
			rebaseline();
			if (applied) toasts.success(t('saved'));
			await moved.afterWrite(candidate, applied);
		},
		ondirty: (value) => (dirty = value)
	});
</script>

<SettingsForm
	section="web-ui"
	{shown}
	title={t('webUI')}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
	bind:form={form.element}
>
	<div class="grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
		<Field
			id="web-ui-host"
			label={t('host')}
			hint={t('webUIHint')}
			changed={form.draft.host !== DEFAULT_WEB_UI.host}
			onreset={() => (form.draft.host = DEFAULT_WEB_UI.host)}
		>
			{#snippet children({ describedBy })}
				<input
					id="web-ui-host"
					class="input font-mono text-[13px]"
					type="text"
					bind:value={form.draft.host}
					placeholder="127.0.0.1"
					aria-describedby={describedBy}
					spellcheck="false"
				/>
			{/snippet}
		</Field>
		<Field
			id="web-ui-port"
			label={t('port')}
			error={form.errors.port ? t('invalidPort') : null}
			changed={form.draft.port.trim() !== DEFAULT_WEB_UI.port}
			onreset={() => {
				form.draft.port = DEFAULT_WEB_UI.port;
				form.errors.port = false;
			}}
		>
			{#snippet children({ describedBy, invalid })}
				<input
					id="web-ui-port"
					class="input font-mono text-[13px]"
					type="text"
					inputmode="numeric"
					bind:value={form.draft.port}
					oninput={() => (form.errors.port = false)}
					required
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
				/>
			{/snippet}
		</Field>
	</div>
</SettingsForm>
