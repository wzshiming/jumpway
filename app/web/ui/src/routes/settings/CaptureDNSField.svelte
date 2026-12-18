<script lang="ts">
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';

	// The DNS a TUN or TPROXY entry answers the queries it captures by: by name, or '' for the default one, or for none
	// without a default, which asks the server each query was sent to.
	interface Props {
		id: string;
		value: string;
		// The names of the DNS, as the config has them saved, and the name of the default one, null for none.
		names: readonly string[];
		defaultName: string | null;
		changed: boolean;
		onreset: () => void;
	}

	let { id, value = $bindable(), names, defaultName, changed, onreset }: Props = $props();

	// A DNS the entry names that the config no longer has stays selectable, so it is not silently replaced.
	const choices = $derived(value && !names.includes(value) ? [value, ...names] : names);
</script>

<Field {id} {changed} {onreset} label={t('captureDNS')} help={t('captureDNSHelp')}>
	{#snippet children({ describedBy })}
		<select {id} class="input" bind:value aria-describedby={describedBy}>
			<option value=""
				>{defaultName === null
					? t('captureDNSAddressed')
					: t('captureDNSDefault', { name: defaultName })}</option
			>
			{#each choices as name (name)}
				<option value={name}>{name}</option>
			{/each}
		</select>
	{/snippet}
</Field>
