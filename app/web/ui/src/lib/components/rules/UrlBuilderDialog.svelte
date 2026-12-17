<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { closeModal, openModal } from '../../dialog';
	import { t, type MessageKey } from '../../i18n.svelte';
	import {
		addressFieldsOf,
		buildURL,
		initialValues,
		layouts,
		openOptions,
		parseURL,
		protocolLabel,
		stackOptions,
		switchLayout,
		type BuilderValues,
		type ProxyLayout
	} from '../../urlBuilder';
	import Button from '../ui/Button.svelte';
	import Field from '../ui/Field.svelte';
	import HelpTip from '../ui/HelpTip.svelte';
	import UrlBuilderLayers from './UrlBuilderLayers.svelte';
	import UrlBuilderOption from './UrlBuilderOption.svelte';

	const TITLE_ID = 'url-builder-title';
	const HINT_ID = 'url-builder-hint';
	const PREVIEW_ID = 'url-builder-preview';
	const STACK_ERROR_ID = 'url-builder-stack-error';

	let dialog: HTMLDialogElement;
	let layout = $state<ProxyLayout>(layouts[0]);
	let values = $state<BuilderValues>({});
	let active = $state(false);
	let pending: ((value: string | null) => void) | null = null;
	let opener: Element | null = null;

	const fields = $derived(addressFieldsOf(layout, values));
	const options = $derived(stackOptions(layout, values));
	// Which entries show their options: those whose options the URL sets, until toggled.
	let expanded = $state<Record<string, boolean>>({});
	// Parameters no field reads get one of their own, decided when the builder opens: emptying it
	// keeps it (and focus in it).
	let hasExtra = $state(false);
	const built = $derived(buildURL(layout, values));

	// Resolves with the chosen URL, or null on Cancel, Escape and unmount; one question at a time.
	export function open(initial: string): Promise<string | null> {
		if (pending) return Promise.resolve(null);
		const parsed = parseURL(initial);
		layout = parsed?.layout ?? layouts[0];
		values = initialValues(layout, parsed?.values ?? {});
		expanded = openOptions(layout, values);
		hasExtra = Boolean(values.extra);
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

	onMount(() => () => settle(null));
</script>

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
				<UrlBuilderOption {layout} entry={options[0]} bind:values bind:expanded />
				{#if layout.scheme}
					<UrlBuilderLayers
						{layout}
						bind:values
						bind:expanded
						{options}
						stack={built.stack}
						errorId={STACK_ERROR_ID}
					/>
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
			{#if layout.scheme && hasExtra}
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
