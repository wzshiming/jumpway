<script lang="ts">
	import { untrack } from 'svelte';
	import { ApiError, configsApi, errorMessage } from '../../lib/api';
	import { busy } from '../../lib/busy.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { moved } from '../../lib/moved.svelte';
	import {
		DEFAULT_WEB_UI,
		parsePort,
		reachableAddress,
		writeFailure,
		type WriteFailure
	} from '../../lib/settings';
	import { toasts } from '../../lib/toast.svelte';
	import type { Address } from '../../lib/types';
	import { focusInvalid } from './save';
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

	let address = $state<AddressDraft>(
		untrack(() => ({ host: stored.host ?? '', port: String(stored.port ?? 0) }))
	);
	let baseline = $state(untrack(() => snapshot(address)));
	let portInvalid = $state(false);
	let saving = $state(false);
	let failure = $state<WriteFailure | null>(null);
	let form = $state<HTMLFormElement | null>(null);

	$effect.pre(() => {
		dirty = snapshot(address) !== baseline;
	});

	async function save() {
		if (busy.value) return;
		const port = parsePort(address.port);
		if (port === null) {
			portInvalid = true;
			await focusInvalid('web-ui', form);
			return;
		}
		failure = null;
		const body: Address = { host: address.host.trim(), port };
		const candidate = reachableAddress(body, location.hostname);
		moved.beginWrite();
		let applied = true;
		saving = true;
		try {
			await busy.run(() => configsApi.updateWebUI(body));
		} catch (reason) {
			saving = false;
			if (reason instanceof ApiError && reason.unreachable) {
				if (!moved.uncertain(candidate)) failure = writeFailure(reason);
				return;
			}
			if (!(reason instanceof ApiError && reason.saved)) {
				failure = writeFailure(reason);
				return;
			}
			applied = false;
			toasts.warning(errorMessage(reason));
		}
		saving = false;
		baseline = snapshot(address);
		if (applied) toasts.success(t('saved'));
		await moved.afterWrite(candidate, applied);
	}
</script>

<SettingsForm
	section="web-ui"
	{shown}
	title={t('webUI')}
	{failure}
	{dirty}
	{saving}
	onsave={() => void save()}
	bind:form
>
	<div class="grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
		<Field
			id="web-ui-host"
			label={t('host')}
			hint={t('webUIHint')}
			changed={address.host !== DEFAULT_WEB_UI.host}
			onreset={() => (address.host = DEFAULT_WEB_UI.host)}
		>
			{#snippet children({ describedBy })}
				<input
					id="web-ui-host"
					class="input font-mono text-[13px]"
					type="text"
					bind:value={address.host}
					placeholder="127.0.0.1"
					aria-describedby={describedBy}
					spellcheck="false"
				/>
			{/snippet}
		</Field>
		<Field
			id="web-ui-port"
			label={t('port')}
			error={portInvalid ? t('invalidPort') : null}
			changed={address.port.trim() !== DEFAULT_WEB_UI.port}
			onreset={() => {
				address.port = DEFAULT_WEB_UI.port;
				portInvalid = false;
			}}
		>
			{#snippet children({ describedBy, invalid })}
				<input
					id="web-ui-port"
					class="input font-mono text-[13px]"
					type="text"
					inputmode="numeric"
					bind:value={address.port}
					oninput={() => (portInvalid = false)}
					required
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
				/>
			{/snippet}
		</Field>
	</div>
</SettingsForm>
