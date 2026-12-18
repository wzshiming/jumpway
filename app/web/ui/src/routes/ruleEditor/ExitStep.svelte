<script lang="ts">
	import { busy } from '../../lib/busy.svelte';
	import HopEditor from '../../lib/components/rules/HopEditor.svelte';
	import BandTitle from '../../lib/components/ui/BandTitle.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { EXIT_ROLES } from '../../lib/rule';
	import type { DraftErrors, HopDraft } from '../../lib/ruleEditor';
	import { settingsRoute } from '../../lib/routes';

	// The proxies connections pass on their way out, in order; none connects directly. The DNS, if any, resolves the
	// domains they go to before they leave.
	interface Props {
		way: HopDraft[];
		// The DNS the rule resolves by; '' for none.
		dns: string;
		errors: DraftErrors;
		// The names of the DNS to choose from; null while unknown.
		dnsChoices: readonly string[] | null;
		// The chain in a sentence: how many hops, and to where.
		summary: string;
		build: (current: string) => Promise<string | null>;
	}

	let {
		way = $bindable(),
		dns = $bindable(),
		errors = $bindable(),
		dnsChoices,
		summary,
		build
	}: Props = $props();

	// A DNS the rule names that the config no longer has stays selectable, so it is not silently dropped.
	const choices = $derived.by(() => {
		const known = dnsChoices ?? [];
		return dns && !known.includes(dns) ? [dns, ...known] : known;
	});
</script>

<fieldset
	class="band"
	disabled={busy.value}
	aria-labelledby="exit-heading"
	aria-describedby="exit-heading-help"
>
	<BandTitle
		id="exit-heading"
		title={t('exitChain')}
		help={t('exitChainHint') + ' ' + t('hopsHint')}
	/>
	<p class="mb-2 text-xs text-fg-muted" data-chain-summary>{summary}</p>
	<HopEditor
		bind:hops={way}
		bind:errors
		idPrefix="exit"
		roles={EXIT_ROLES}
		hint="hopsHint"
		{build}
	/>
	<div class="mt-4 max-w-sm">
		<Field id="exit-dns" label={t('ruleDNS')} help={t('ruleDNSHelp')}>
			{#snippet children({ describedBy })}
				<select id="exit-dns" class="input" bind:value={dns} aria-describedby={describedBy}>
					<option value="">{t('ruleDNSNone')}</option>
					{#each choices as name (name)}
						<option value={name}>{name}</option>
					{/each}
				</select>
			{/snippet}
		</Field>
		{#if dnsChoices !== null && dnsChoices.length === 0}
			<p class="mt-1 text-xs text-fg-muted" data-dns-empty>
				<a href={settingsRoute('dns')} class="text-link hover:underline">{t('ruleDNSAdd')}</a>
			</p>
		{/if}
	</div>
</fieldset>
