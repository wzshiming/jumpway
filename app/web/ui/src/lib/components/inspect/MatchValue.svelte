<script lang="ts">
	import { tooltip } from '../../actions/tooltip.svelte';
	import { networkAddress } from '../../explainRules';
	import { ipOf } from '../../geo';
	import { t } from '../../i18n.svelte';
	import Address from './Address.svelte';

	// One value a rule matches: an IP address or network gets the tag of its address (so a range
	// shows its scope, LAN or loopback), a @set is a chip whose hover lists its networks, and
	// anything else (a domain pattern, a port) is the text alone.
	interface Props {
		value: string;
		// Every set the rules name, with its networks; a set missing here has no hover.
		sets?: ReadonlyMap<string, readonly string[]>;
	}

	let { value, sets }: Props = $props();
	const SHOWN = 12;
	const set = $derived(value.startsWith('@') ? value.slice(1) : null);
	const networks = $derived(set === null ? null : (sets?.get(set) ?? null));
	const hint = $derived(
		networks === null
			? null
			: networks.length
				? [
						...networks.slice(0, SHOWN),
						...(networks.length > SHOWN
							? [t('explainMoreNetworks', { count: networks.length - SHOWN })]
							: [])
					].join('\n')
				: t('explainNoNetworks')
	);
	const ip = $derived(set === null ? ipOf(networkAddress(value)) : null);
</script>

{#if set !== null}
	<span
		class="-my-0.5 inline-block rounded-md bg-surface-2 px-1.5 py-0.5 align-middle font-mono text-xs leading-4 text-fg {hint
			? 'cursor-help'
			: ''}"
		data-match-set={set}
		use:tooltip={hint}>{value}</span
	>
{:else if ip}
	<Address address={ip} label={value} data-match-value={value} />
{:else}
	<span class="font-mono [overflow-wrap:anywhere]" data-match-value={value}>{value}</span>
{/if}
