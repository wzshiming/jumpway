<script lang="ts">
	import {
		DOWNLOAD_DEFAULT,
		DOWNLOAD_DIRECT,
		downloadDefaultLabel,
		downloadLabel,
		downloadRuleChoices
	} from '../../lib/downloads';

	// How something is downloaded: directly or through a proxy rule and, for a download that can choose a rule of its
	// own, as the download rule of the defaults says, which its default option names.
	interface Props {
		id: string;
		// The choice, see DOWNLOAD_DEFAULT; for the download rule of the defaults itself, '' or a rule's name.
		value: string;
		// The proxy rules a download can go through.
		proxyRules: string[];
		// The download rule of the defaults, which the default option follows, '' when it downloads directly; null for
		// the download rule of the defaults itself, which follows none.
		inherited?: string | null;
		disabled?: boolean;
		describedBy?: string;
	}

	let {
		id,
		value = $bindable(),
		proxyRules,
		inherited = null,
		disabled = false,
		describedBy
	}: Props = $props();

	const rules = $derived(downloadRuleChoices(proxyRules, value));
</script>

<select {id} class="input" bind:value {disabled} aria-describedby={describedBy}>
	{#if inherited === null}
		<option value="">{downloadLabel('')}</option>
	{:else}
		<option value={DOWNLOAD_DEFAULT}>{downloadDefaultLabel(inherited)}</option>
		<option value={DOWNLOAD_DIRECT}>{downloadLabel('')}</option>
	{/if}
	{#each rules as name (name)}
		<option value={name}>{downloadLabel(name)}</option>
	{/each}
</select>
