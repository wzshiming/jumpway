<script lang="ts">
	import { t, type MessageKey } from '../../i18n.svelte';
	import {
		optionField,
		optionsKey,
		type BuilderValues,
		type LayerOption,
		type ProxyLayout,
		type StackOptions
	} from '../../urlBuilder';
	import Field from '../ui/Field.svelte';

	// The options of the proxy or of one layer, folded under a summary, or a note naming the layer above that sets
	// them. Edits values in place; expanded keeps whether each entry's options show.
	interface Props {
		layout: ProxyLayout;
		entry: StackOptions | undefined;
		values: BuilderValues;
		expanded: Record<string, boolean>;
	}

	let { layout, entry, values = $bindable(), expanded = $bindable() }: Props = $props();
</script>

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

{#if entry && entry.options.length}
	{@const set = entry.options.filter((option) => values[optionField(option.key)]).length}
	<details
		class="rounded-md border-l-2 border-line pl-3"
		bind:open={expanded[optionsKey(entry)]}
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
				entry.shared === layout.scheme ? entry.shared : t('builderLayer', { number: entry.shared })
		})}
	</p>
{/if}
