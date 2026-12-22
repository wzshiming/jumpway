<script lang="ts" module>
	import { BANDWIDTH_SIZES, DEFAULT_BANDWIDTH_SIZE } from '../../lib/diagnostics';
	import { readStorage, writeStorage } from '../../lib/storage';

	const SIZE_KEY = 'jumpway.bandwidth.size';

	// The size of a download, as chosen and kept: the views of the bandwidth test share it.
	export function useSize() {
		const stored = Number(readStorage(SIZE_KEY));
		let bytes = $state<number>(
			(BANDWIDTH_SIZES as readonly number[]).includes(stored) ? stored : DEFAULT_BANDWIDTH_SIZE
		);
		return {
			get bytes() {
				return bytes;
			},
			set(next: number) {
				bytes = next;
				writeStorage(SIZE_KEY, String(next));
			}
		};
	}
</script>

<script lang="ts">
	import { formatMB } from '../../lib/diagnostics';
	import { t } from '../../lib/i18n.svelte';

	interface Props {
		size: ReturnType<typeof useSize>;
		disabled?: boolean;
		// What an option reads, where it tells more than the megabytes.
		option?: (bytes: number) => string;
	}

	let { size, disabled = false, option = (bytes) => formatMB(bytes) + ' MB' }: Props = $props();
</script>

<label>
	<span class="field-label">{t('bandwidthSize')}</span>
	<select
		class="input w-auto"
		value={size.bytes}
		{disabled}
		onchange={(event) => size.set(Number(event.currentTarget.value))}
		data-bandwidth-size
	>
		{#each BANDWIDTH_SIZES as bytes (bytes)}
			<option value={bytes}>{option(bytes)}</option>
		{/each}
	</select>
</label>
