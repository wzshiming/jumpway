<script lang="ts">
	import { onMount, tick } from 'svelte';
	import IconArrowDown from '~icons/lucide/arrow-down';
	import IconArrowUp from '~icons/lucide/arrow-up';
	import IconPlus from '~icons/lucide/plus';
	import IconX from '~icons/lucide/x';
	import { closeModal, openModal } from '../../dialog';
	import { t, type MessageKey } from '../../i18n.svelte';
	import {
		addLayer,
		addressFieldsOf,
		buildURL,
		catalog,
		changeStack,
		checkStack,
		initialValues,
		layouts,
		moveLayer,
		parseURL,
		removeLayer,
		setLayer,
		stackOf,
		switchLayout,
		optionField,
		stackOptions,
		type LayerOption,
		type BuilderValues,
		type ProxyLayout
	} from '../../urlBuilder';
	import Button from '../ui/Button.svelte';
	import Field from '../ui/Field.svelte';
	import HelpTip from '../ui/HelpTip.svelte';
	import IconButton from '../ui/IconButton.svelte';

	const TITLE_ID = 'url-builder-title';
	const HINT_ID = 'url-builder-hint';
	const PREVIEW_ID = 'url-builder-preview';
	const STACK_ERROR_ID = 'url-builder-stack-error';

	let dialog: HTMLDialogElement;
	let layout = $state<ProxyLayout>(layouts[0]);

	// The scheme as it is written in a URL, and the layout's name where it says more (ss, cmd:, nc:).
	const protocolLabel = (entry: ProxyLayout) => {
		const scheme =
			entry.scheme ?? entry.inputs.find((input) => input.kind === 'span')?.value ?? entry.name;
		const short = scheme.replace(/:$/, '');
		return short === entry.name ? scheme : `${scheme} (${entry.name})`;
	};
	let values = $state<BuilderValues>({});
	let active = $state(false);
	let pending: ((value: string | null) => void) | null = null;
	let opener: Element | null = null;

	const fields = $derived(addressFieldsOf(layout, values));
	const layers = $derived(stackOf(values));
	const options = $derived(stackOptions(layout, values));
	// Which entries show their options: those whose options the URL sets, until toggled.
	let expanded = $state<Record<string, boolean>>({});
	const entryKey = (entry: { index: number; name: string }) => `${entry.index}:${entry.name}`;
	const built = $derived(buildURL(layout, values));
	const layerId = (index: number) => 'url-builder-layer-' + index;

	// Resolves with the chosen URL, or null on Cancel, Escape and unmount; one question at a time.
	export function open(initial: string): Promise<string | null> {
		if (pending) return Promise.resolve(null);
		const parsed = parseURL(initial);
		layout = parsed?.layout ?? layouts[0];
		values = initialValues(layout, parsed?.values ?? {});
		expanded = Object.fromEntries(
			stackOptions(layout, values).map((entry) => [
				entryKey(entry),
				entry.options.some((option) => values[optionField(option.key)])
			])
		);
		opener = document.activeElement;
		active = true;
		return new Promise<string | null>((resolve) => {
			pending = resolve;
			void tick().then(() => {
				if (pending !== resolve) return;
				openModal(dialog);
				dialog.querySelector<HTMLElement>('[data-builder-fields] :is(input, select)')?.focus();
			});
		});
	}

	function settle(value: string | null) {
		const resolve = pending;
		pending = null;
		active = false;
		if (dialog?.open) closeModal(dialog);
		if (opener instanceof HTMLElement) opener.focus();
		opener = null;
		resolve?.(value);
	}

	// Another protocol starts from that layout's defaults, keeping the layers and network it is carried over.
	function selectLayout(name: string) {
		const next = layouts.find((entry) => entry.name === name);
		if (!next) return;
		values = switchLayout(layout, values, next);
		layout = next;
	}

	async function focus(id: string) {
		await tick();
		document.getElementById(id)?.focus();
	}

	// A new layer is the first one that keeps the stack fitting, innermost, or TLS when none does.
	function appendLayer() {
		const proxy = layout.scheme ?? '';
		const current = stackOf(values);
		const fitting = catalog.adapters.find(
			(adapter) => !checkStack(proxy, [...current, adapter.name], values.network ?? '')
		);
		values = addLayer(layout, values, (fitting ?? catalog.adapters[0]).name);
		void focus(layerId(current.length));
	}

	function dropLayer(index: number) {
		const count = stackOf(values).length;
		values = removeLayer(layout, values, index);
		void focus(count > 1 ? layerId(Math.min(index, count - 2)) : 'url-builder-add-layer');
	}

	function shiftLayer(index: number, offset: -1 | 1) {
		values = moveLayer(layout, values, index, offset);
		void focus(layerId(index + offset));
	}

	onMount(() => () => settle(null));
</script>

{#snippet optionFields(entry: (typeof options)[number] | undefined)}
	{#if entry && entry.options.length}
		{@const set = entry.options.filter((option) => values[optionField(option.key)]).length}
		<details
			class="rounded-md border-l-2 border-line pl-3"
			bind:open={expanded[entryKey(entry)]}
			data-builder-options={entry.name}
		>
			<summary class="cursor-pointer py-0.5 text-xs text-fg-muted select-none">
				{set ? t('builderOptionsSet', { count: set }) : t('builderOptions')}
			</summary>
			<div class="space-y-2 pt-1 pb-1">
				{#each entry.options as option (option.key)}
					{@render optionInput(option)}
				{/each}
				{#if entry.shared}
					<p class="text-xs text-fg-muted">
						{t('builderOptionsShared', { layer: t('builderLayer', { number: entry.shared }) })}
					</p>
				{/if}
			</div>
		</details>
	{:else if entry?.shared}
		<p class="border-l-2 border-line pl-3 text-xs text-fg-muted" data-builder-options={entry.name}>
			{t('builderOptionsShared', {
				layer:
					entry.shared === layout.scheme
						? entry.shared
						: t('builderLayer', { number: entry.shared })
			})}
		</p>
	{/if}
{/snippet}

{#snippet optionInput(option: LayerOption)}
	{@const id = 'url-builder-opt-' + option.key}
	{@const field = optionField(option.key)}
	{#if option.kind === 'bool'}
		<label class="flex items-center gap-2 text-sm">
			<input
				{id}
				type="checkbox"
				checked={values[field] === 'true'}
				onchange={(event) => (values[field] = event.currentTarget.checked ? 'true' : '')}
			/>
			{t(`option.${option.key}` as MessageKey)}
		</label>
	{:else}
		<Field {id} label={t(`option.${option.key}` as MessageKey)} optional>
			{#snippet children()}
				{#if option.kind === 'select'}
					<select {id} class="input" bind:value={values[field]}>
						{#each option.items ?? [] as item (item)}
							<option value={item}>{item || t('builderOptionDefault')}</option>
						{/each}
					</select>
				{:else}
					<input
						{id}
						class="input font-mono text-[13px]"
						type={option.kind === 'secret' ? 'password' : 'text'}
						bind:value={values[field]}
						placeholder={option.placeholder === '{host}'
							? values.host?.trim() || undefined
							: option.placeholder}
						autocomplete={option.kind === 'secret' ? 'new-password' : 'off'}
						autocapitalize="none"
						spellcheck="false"
					/>
				{/if}
			{/snippet}
		</Field>
	{/if}
{/snippet}

<dialog
	bind:this={dialog}
	class="m-auto w-[min(440px,calc(100vw-2rem))] rounded-lg border border-line bg-surface p-0 text-fg shadow-xl"
	aria-labelledby={TITLE_ID}
	onclose={() => {
		if (pending && !dialog.open) settle(null);
	}}
>
	{#if active}
		<!-- Enter submits only through the enabled "Use URL" button; every other control is type=button. -->
		<form
			class="space-y-3 p-5"
			novalidate
			autocomplete="off"
			onsubmit={(event) => {
				event.preventDefault();
				if (built.valid) settle(built.url);
			}}
		>
			<h2 id={TITLE_ID} class="text-base font-semibold">{t('builderTitle')}</h2>
			<fieldset
				class="space-y-2 rounded-md border border-line p-3"
				aria-describedby={built.stack ? STACK_ERROR_ID : undefined}
				data-builder-stack
			>
				<legend class="field-label flex items-center gap-1 px-1">
					{t('builderStack')}
					{#if layout.scheme}
						<HelpTip concept={t('builderStack')} text={t('builderStackHint')} />
					{/if}
				</legend>
				<Field id="url-builder-protocol" label={t('protocol')}>
					{#snippet children()}
						<select
							id="url-builder-protocol"
							class="input"
							value={layout.name}
							onchange={(event) => selectLayout(event.currentTarget.value)}
						>
							<optgroup label={t('builderProxies')}>
								{#each layouts.filter((entry) => entry.scheme) as entry (entry.name)}
									<option value={entry.name}>{protocolLabel(entry)}</option>
								{/each}
							</optgroup>
							<optgroup label={t('builderCommands')}>
								{#each layouts.filter((entry) => !entry.scheme) as entry (entry.name)}
									<option value={entry.name}>{protocolLabel(entry)}</option>
								{/each}
							</optgroup>
						</select>
					{/snippet}
				</Field>
				{@render optionFields(options[0])}
				{#if layout.scheme}
					{#each layers as layer, index (index)}
						<div class="flex items-end gap-1">
							<div class="min-w-0 flex-1">
								<Field id={layerId(index)} label={t('builderLayer', { number: index + 1 })}>
									{#snippet children()}
										<select
											id={layerId(index)}
											class="input"
											value={layer}
											onchange={(event) =>
												(values = setLayer(layout, values, index, event.currentTarget.value))}
										>
											{#each catalog.adapters as adapter (adapter.name)}
												<option value={adapter.name}
													>{t(`layer.${adapter.name}` as MessageKey)}</option
												>
											{/each}
										</select>
									{/snippet}
								</Field>
							</div>
							<IconButton
								label={t('up')}
								disabled={index === 0}
								onclick={() => shiftLayer(index, -1)}
							>
								<IconArrowUp class="size-4" aria-hidden="true" />
							</IconButton>
							<IconButton
								label={t('down')}
								disabled={index === layers.length - 1}
								onclick={() => shiftLayer(index, 1)}
							>
								<IconArrowDown class="size-4" aria-hidden="true" />
							</IconButton>
							<IconButton label={t('remove')} onclick={() => dropLayer(index)}>
								<IconX class="size-4" aria-hidden="true" />
							</IconButton>
						</div>
						{@render optionFields(options[index + 1])}
					{/each}
					<Button id="url-builder-add-layer" variant="ghost" onclick={appendLayer}>
						<IconPlus class="size-4" aria-hidden="true" />
						{t('builderAddLayer')}
					</Button>
					<Field id="url-builder-network" label={t('field.network')}>
						{#snippet children()}
							<select
								id="url-builder-network"
								class="input"
								value={values.network}
								onchange={(event) =>
									(values = changeStack(layout, values, {
										network: event.currentTarget.value
									}))}
							>
								<option value="">{t('network.auto')}</option>
								{#each catalog.networks as network (network.name)}
									<option value={network.name}>{t(`network.${network.name}` as MessageKey)}</option>
								{/each}
							</select>
						{/snippet}
					</Field>
					{#if built.stack}
						<p id={STACK_ERROR_ID} class="text-xs text-danger">
							{t('builderStackError', {
								layer: built.stack.layer,
								plane: t(`plane.${built.stack.plane}`)
							})}
						</p>
					{/if}
				{/if}
			</fieldset>
			<div class="space-y-3" data-builder-fields>
				{#each fields as field (layout.name + '/' + field.name)}
					{@const id = 'url-builder-' + field.name}
					<Field
						{id}
						label={t(field.label ?? (`field.${field.name}` as MessageKey))}
						optional={field.option === true}
					>
						{#snippet children()}
							{#if field.kind === 'select'}
								<select {id} class="input" bind:value={values[field.name]}>
									{#each field.items ?? [] as item (item)}
										<option value={item}>{item}</option>
									{/each}
								</select>
							{:else}
								<input
									{id}
									class="input font-mono text-[13px]"
									type={field.kind === 'password' ? 'password' : 'text'}
									bind:value={values[field.name]}
									placeholder={field.placeholder ??
										(field.name === 'port'
											? field.value
											: field.kind === 'file'
												? '~/.ssh/id_ed25519'
												: undefined)}
									inputmode={field.name === 'port' ? 'numeric' : undefined}
									autocomplete={field.kind === 'password' ? 'new-password' : 'off'}
									autocapitalize="none"
									spellcheck="false"
								/>
							{/if}
						{/snippet}
					</Field>
				{/each}
			</div>
			{#if layout.scheme && values.extra}
				<Field id="url-builder-extra" label={t('builderExtra')} optional>
					{#snippet children()}
						<input
							id="url-builder-extra"
							class="input font-mono text-[13px]"
							bind:value={values.extra}
							autocomplete="off"
							autocapitalize="none"
							spellcheck="false"
						/>
					{/snippet}
				</Field>
			{/if}
			<div>
				<p id="{PREVIEW_ID}-label" class="field-label">{t('preview')}</p>
				<output
					id={PREVIEW_ID}
					aria-labelledby="{PREVIEW_ID}-label"
					class="block min-h-8 rounded-md bg-surface-2 px-2.5 py-1.5 font-mono text-[13px] break-all"
				>
					{built.url}
				</output>
			</div>
			<p id={HINT_ID} role="status" class="min-h-4 text-xs text-fg-muted">
				{built.hint ? t(built.hint) : ''}
			</p>
			<div class="flex justify-end gap-2 pt-1">
				<Button variant="secondary" onclick={() => settle(null)}>{t('cancel')}</Button>
				<Button variant="primary" type="submit" disabled={!built.valid}>{t('useURL')}</Button>
			</div>
		</form>
	{/if}
</dialog>
