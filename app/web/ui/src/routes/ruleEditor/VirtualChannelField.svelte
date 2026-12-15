<script lang="ts">
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';

	// A virtual channel's name, with the channels other rules use offered as suggestions.
	interface Props {
		id: string;
		value: string;
		hint: string;
		error: string | null;
		channels: readonly string[];
		// Typing clears the field's error.
		oninput: () => void;
	}

	let { id, value = $bindable(), hint, error, channels, oninput }: Props = $props();
</script>

<Field {id} label={t('virtualChannel')} {hint} {error}>
	{#snippet children({ describedBy, invalid })}
		<input
			{id}
			class="input font-mono text-[13px]"
			type="text"
			list="{id}-list"
			bind:value
			{oninput}
			required
			aria-invalid={invalid || undefined}
			aria-describedby={describedBy}
			autocapitalize="off"
			spellcheck="false"
		/>
		<datalist id="{id}-list">
			{#each channels as channel (channel)}
				<option value={channel}></option>
			{/each}
		</datalist>
	{/snippet}
</Field>
