<script lang="ts">
	import { openInitially } from '../../actions/openInitially';
	import { t } from '../../i18n.svelte';
	import {
		PROTOCOLS,
		type DraftErrors,
		type ProtocolDraft,
		type ProtocolType,
		type RuleDraft
	} from '../../ruleEditor';
	import { fieldsOf, layoutFor } from '../../urlBuilder';
	import Field from '../ui/Field.svelte';

	interface Props {
		listen: RuleDraft['listen'];
		errors: DraftErrors;
	}

	let { listen = $bindable(), errors = $bindable() }: Props = $props();

	const ciphers =
		fieldsOf(layoutFor('shadowsocks')!).find((input) => input.name === 'encrypto')?.items ?? [];

	const ss = $derived(listen.protocols.find((row) => row.type === 'ss')!);
	const ssIndex = $derived(listen.protocols.findIndex((row) => row.type === 'ss'));
	// Every protocol but Shadowsocks, whose required cipher keeps it out of the folded section.
	const others = $derived(
		listen.protocols.map((row, index) => ({ row, index })).filter(({ row }) => row.type !== 'ss')
	);
	// The Shadowsocks password error sits on the field it actually reads; the shared field also
	// answers for a shared password no username covers.
	const sharedPasswordError = $derived(
		(ss.custom ? undefined : errors.ssPassword) ?? errors.listenPassword
	);
	const rowError = (type: ProtocolType, name: 'username' | 'password') =>
		errors.protocolErrors?.[type]?.[name];
	const fieldError = (row: ProtocolDraft, name: 'username' | 'password') =>
		(row.type === 'ss' && name === 'password' && row.custom ? errors.ssPassword : undefined) ??
		rowError(row.type, name);
	const clearFieldError = (row: ProtocolDraft, name: 'username' | 'password') => {
		if (row.type === 'ss' && name === 'password') errors.ssPassword = undefined;
		const entry = errors.protocolErrors?.[row.type];
		if (entry) entry[name] = undefined;
	};
</script>

<fieldset class="mt-4">
	<legend class="field-label">{t('protocols')}</legend>
	<div class="flex flex-wrap gap-x-5 gap-y-2">
		{#each listen.protocols as row, index (row.type)}
			<label class="inline-flex h-8 items-center gap-2 text-sm">
				<input
					id="protocol-{row.type}"
					type="checkbox"
					class="size-4 accent-accent"
					bind:checked={row.enabled}
					onchange={() => (errors.protocols = undefined)}
					aria-invalid={errors.protocols ? true : undefined}
					aria-describedby={errors.protocols ? 'protocols-error' : undefined}
				/>
				{PROTOCOLS[index].label}
			</label>
		{/each}
	</div>
	{#if errors.protocols}
		<p id="protocols-error" class="mt-1 text-xs text-danger">{t(errors.protocols)}</p>
	{/if}
</fieldset>
<h3 class="mt-5 mb-2 text-sm font-medium">{t('authTitle')}</h3>
<div class="grid gap-4 sm:grid-cols-2">
	<Field
		id="listen-username"
		label={t('username')}
		changed={listen.username !== ''}
		onreset={() => {
			listen.username = '';
			errors.listenUsername = undefined;
		}}
		optional
		hint={t('credentialsHint')}
		error={errors.listenUsername ? t(errors.listenUsername) : null}
	>
		{#snippet children({ describedBy, invalid })}
			<input
				id="listen-username"
				class="input"
				type="text"
				bind:value={listen.username}
				oninput={() => (errors.listenUsername = undefined)}
				aria-invalid={invalid || undefined}
				aria-describedby={describedBy}
				spellcheck="false"
			/>
		{/snippet}
	</Field>
	<Field
		id="listen-password"
		label={t('password')}
		changed={listen.password !== ''}
		onreset={() => {
			listen.password = '';
			errors.ssPassword = undefined;
			errors.listenPassword = undefined;
		}}
		optional
		error={sharedPasswordError ? t(sharedPasswordError) : null}
	>
		{#snippet children({ describedBy, invalid })}
			<input
				id="listen-password"
				class="input"
				type="password"
				bind:value={listen.password}
				oninput={() => {
					errors.ssPassword = undefined;
					errors.listenPassword = undefined;
				}}
				aria-invalid={invalid || undefined}
				aria-describedby={describedBy}
				autocomplete="new-password"
			/>
		{/snippet}
	</Field>
</div>
{#snippet protocolRow(row: ProtocolDraft, index: number)}
	<fieldset class="mt-4" aria-labelledby="protocol-{row.type}-heading">
		<legend
			class="flex w-full items-center justify-between gap-3 border-b border-line pb-2 text-sm font-medium"
		>
			<span id="protocol-{row.type}-heading">{PROTOCOLS[index].label}</span>
			<label class="inline-flex h-8 shrink-0 items-center gap-2 font-normal">
				<input
					id="protocol-{row.type}-custom"
					type="checkbox"
					class="size-4 accent-accent"
					bind:checked={row.custom}
				/>
				{t('customCredentials')}
			</label>
		</legend>
		<div class="grid gap-4 sm:grid-cols-2" class:mt-3={row.custom || row.type === 'ss'}>
			{#if row.type === 'ss'}
				<Field
					id="protocol-ss-cipher"
					label={t('cipher')}
					error={errors.ssCipher ? t(errors.ssCipher) : null}
				>
					{#snippet children({ describedBy, invalid })}
						<select
							id="protocol-ss-cipher"
							class="input"
							bind:value={row.cipher}
							onchange={() => (errors.ssCipher = undefined)}
							aria-invalid={invalid || undefined}
							aria-describedby={describedBy}
						>
							{#if !row.cipher}
								<option value=""></option>
							{:else if !ciphers.includes(row.cipher)}
								<option value={row.cipher}>{row.cipher}</option>
							{/if}
							{#each ciphers as item (item)}
								<option value={item}>{item}</option>
							{/each}
						</select>
					{/snippet}
				</Field>
			{/if}
			{#if row.custom}
				{#each PROTOCOLS[index].fields as name (name)}
					{@const error = fieldError(row, name)}
					<Field
						id="protocol-{row.type}-{name}"
						label={t(name)}
						error={error ? t(error) : null}
						changed={row[name] !== ''}
						onreset={() => {
							row[name] = '';
							clearFieldError(row, name);
						}}
					>
						{#snippet children({ describedBy, invalid })}
							<input
								id="protocol-{row.type}-{name}"
								class="input"
								type={name === 'password' ? 'password' : 'text'}
								bind:value={row[name]}
								oninput={() => clearFieldError(row, name)}
								aria-invalid={invalid || undefined}
								aria-describedby={describedBy}
								autocomplete={name === 'password' ? 'new-password' : undefined}
								spellcheck="false"
							/>
						{/snippet}
					</Field>
				{/each}
			{/if}
		</div>
	</fieldset>
{/snippet}

{#if ssIndex >= 0 && listen.protocols[ssIndex].enabled}
	{@render protocolRow(listen.protocols[ssIndex], ssIndex)}
{/if}
{#if others.some(({ row }) => row.enabled)}
	<details
		class="advanced mt-5"
		use:openInitially={others.some(({ row }) => row.enabled && row.custom)}
	>
		<summary>{t('perProtocolCredentials')}</summary>
		{#each others as { row, index } (row.type)}
			{#if row.enabled}
				{@render protocolRow(row, index)}
			{/if}
		{/each}
	</details>
{/if}
