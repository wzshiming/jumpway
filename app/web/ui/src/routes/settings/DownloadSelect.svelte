<script lang="ts">
	import {
		DOWNLOAD_DEFAULT,
		DOWNLOAD_DIRECT,
		downloadDefaultLabel,
		downloadRuleChoices
	} from '../../lib/downloads';
	import { t } from '../../lib/i18n.svelte';

	// How something is downloaded: directly or through a proxy rule and, for a download that can choose a rule of its
	// own, as the download rule of the configuration says, which its default option names.
	interface Props {
		id: string;
		// The choice, see DOWNLOAD_DEFAULT; for the download rule of the configuration itself, '' or a rule's name.
		value: string;
		// The proxy rules a download can go through.
		proxyRules: string[];
		// The download rule of the configuration, which the default option follows, '' when it downloads directly;
		// null for the download rule of the configuration itself, which follows none.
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
		<option value="">{t('downloadDirect')}</option>
	{:else}
		<option value={DOWNLOAD_DEFAULT}>{downloadDefaultLabel(inherited)}</option>
		<option value={DOWNLOAD_DIRECT}>{t('downloadDirect')}</option>
	{/if}
	{#each rules as name (name)}
		<option value={name}>{t('downloadViaRule', { rule: name })}</option>
	{/each}
</select>
