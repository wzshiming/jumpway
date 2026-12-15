<script lang="ts">
	import { busy } from '../../lib/busy.svelte';
	import HopEditor from '../../lib/components/rules/HopEditor.svelte';
	import BandTitle from '../../lib/components/ui/BandTitle.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { EXIT_ROLES } from '../../lib/rule';
	import type { DraftErrors, HopDraft } from '../../lib/ruleEditor';

	// The proxies connections pass on their way out, in order; none connects directly.
	interface Props {
		way: HopDraft[];
		errors: DraftErrors;
		// The chain in a sentence: how many hops, and to where.
		summary: string;
		build: (current: string) => Promise<string | null>;
	}

	let { way = $bindable(), errors = $bindable(), summary, build }: Props = $props();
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
</fieldset>
