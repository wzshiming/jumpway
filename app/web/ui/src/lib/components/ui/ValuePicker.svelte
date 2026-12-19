<script module lang="ts">
	// One value to choose: how it reads, and what else finds it, such as its code.
	export interface PickerOption {
		value: string;
		label: string;
		code?: string;
	}
</script>

<script lang="ts">
	import { tick } from 'svelte';
	import IconChevronDown from '~icons/lucide/chevron-down';
	import IconX from '~icons/lucide/x';
	import { t } from '../../i18n.svelte';

	// Many values to choose several from: those chosen stay in view, each to be taken out, and the
	// others are found by searching a list that opens under them. Nothing is typed as a value.
	interface Props {
		id: string;
		// Names the group, and what is searched.
		label: string;
		options: readonly PickerOption[];
		// The values chosen, in their order; one that is no option stays, to be taken out.
		selected: readonly string[];
		ontoggle: (value: string) => void;
		invalid?: boolean;
		describedby?: string;
	}

	let { id, label, options, selected, ontoggle, invalid = false, describedby }: Props = $props();

	let open = $state(false);
	let query = $state('');

	const optionOf = $derived(new Map(options.map((option) => [option.value, option])));
	const chosen = $derived(
		selected.map((value) => optionOf.get(value) ?? { value, label: value, code: undefined })
	);
	const held = $derived(new Set(selected));
	const found = $derived.by(() => {
		const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
		if (!words.length) return options;
		return options.filter((option) => {
			const text = `${option.label} ${option.code ?? ''} ${option.value}`.toLowerCase();
			return words.every((word) => text.includes(word));
		});
	});

	async function focus(target: string) {
		await tick();
		document.getElementById(target)?.focus();
	}

	function toggleOpen() {
		open = !open;
		query = '';
		if (open) void focus(id + '-search');
	}

	function close() {
		open = false;
		query = '';
		void focus(id);
	}

	// Enter chooses the one value the search leaves, and never sends the form the picker is in.
	function onSearchKey(event: KeyboardEvent) {
		if (event.key === 'Enter') {
			event.preventDefault();
			if (found.length === 1) {
				ontoggle(found[0].value);
				query = '';
			}
		} else if (event.key === 'Escape') {
			event.preventDefault();
			event.stopPropagation();
			close();
		}
	}

	function remove(value: string) {
		ontoggle(value);
		void focus(id);
	}
</script>

<div class="min-w-0" role="group" aria-label={label} data-picker>
	<div class="flex min-h-8 min-w-0 flex-wrap items-center gap-1.5">
		{#each chosen as option (option.value)}
			<span
				class="inline-flex max-w-full items-center gap-1 rounded-md border border-line bg-surface py-0.5 pr-0.5 pl-2 text-xs"
				data-picked={option.value}
			>
				<span class="truncate">{option.label}</span>
				{#if option.code}
					<span class="font-mono text-fg-muted">{option.code}</span>
				{/if}
				<button
					type="button"
					class="flex size-5 shrink-0 items-center justify-center rounded text-fg-muted hover:bg-surface-2 hover:text-fg"
					aria-label={t('picker.remove', { value: option.label })}
					onclick={() => remove(option.value)}
				>
					<IconX class="size-3.5" aria-hidden="true" />
				</button>
			</span>
		{/each}
		<button
			{id}
			type="button"
			class="inline-flex h-7 items-center gap-1 rounded-md border bg-surface px-2 text-xs text-fg hover:bg-surface-2 {invalid
				? 'border-danger'
				: 'border-line'}"
			aria-expanded={open}
			aria-controls="{id}-panel"
			aria-describedby={describedby}
			onclick={toggleOpen}
		>
			{chosen.length ? t('picker.more') : t('picker.choose')}
			<IconChevronDown
				class="size-3.5 text-fg-muted transition-transform {open ? 'rotate-180' : ''}"
				aria-hidden="true"
			/>
		</button>
	</div>
	{#if open}
		<div
			id="{id}-panel"
			class="mt-1.5 rounded-md border border-line bg-surface p-2"
			data-picker-panel
		>
			<input
				id="{id}-search"
				class="input"
				type="search"
				bind:value={query}
				onkeydown={onSearchKey}
				placeholder={t('picker.search')}
				aria-label={t('picker.searchIn', { label })}
				spellcheck="false"
				autocomplete="off"
				autocapitalize="none"
			/>
			{#if found.length}
				<ul class="mt-1.5 max-h-56 overflow-y-auto" aria-label={label}>
					{#each found as option (option.value)}
						<li>
							<label
								class="flex cursor-pointer items-center gap-2 rounded px-1.5 py-1 text-[13px] hover:bg-surface-2"
							>
								<input
									type="checkbox"
									class="size-3.5 shrink-0 accent-accent"
									checked={held.has(option.value)}
									onchange={() => ontoggle(option.value)}
									onkeydown={(event) => {
										if (event.key === 'Escape') {
											event.preventDefault();
											event.stopPropagation();
											close();
										}
									}}
								/>
								<span class="min-w-0 truncate">{option.label}</span>
								{#if option.code}
									<span class="ml-auto shrink-0 font-mono text-xs text-fg-muted">{option.code}</span
									>
								{/if}
							</label>
						</li>
					{/each}
				</ul>
			{:else}
				<p class="mt-1.5 px-1.5 py-1 text-xs text-fg-muted" data-picker-none>{t('picker.none')}</p>
			{/if}
			<div class="mt-1.5 flex items-center justify-between gap-2">
				<span class="text-xs text-fg-muted" aria-live="polite">
					{t('picker.count', { count: chosen.length })}
				</span>
				<button type="button" class="text-xs text-link hover:underline" onclick={close}>
					{t('picker.done')}
				</button>
			</div>
		</div>
	{/if}
</div>
