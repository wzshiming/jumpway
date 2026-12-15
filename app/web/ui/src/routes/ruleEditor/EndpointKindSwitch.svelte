<script lang="ts">
	import { t } from '../../lib/i18n.svelte';
	import type { EndpointKind } from '../../lib/ruleEditor';

	// An endpoint is an address or a virtual channel; the segment switches between their fields.
	interface Props {
		name: string;
		value: EndpointKind;
		// What the address option is called on this side.
		addressLabel: string;
	}

	let { name, value = $bindable(), addressLabel }: Props = $props();
</script>

<fieldset>
	<legend class="sr-only">{t('endpointKind')}</legend>
	<div class="segment">
		<label>
			<input type="radio" {name} value="address" bind:group={value} />
			{addressLabel}
		</label>
		<label>
			<input type="radio" {name} value="virtual" bind:group={value} />
			{t('virtualChannelOption')}
		</label>
	</div>
</fieldset>
