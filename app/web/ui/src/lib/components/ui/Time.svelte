<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { tooltip } from '../../actions/tooltip.svelte';
	import { now } from '../../clock.svelte';
	import {
		DASH,
		formatAgo,
		formatDateTime,
		formatDuration,
		formatShortTime,
		text
	} from '../../format';

	// One way to show a moment: the text the place needs, the exact local date and time as the
	// tooltip (or how long ago, where the text already is the date and time), and a machine
	// readable `datetime`. Relative text keeps counting on its own, a second at a time.
	//   ago       "3 s ago"            — when something last happened
	//   duration  "1 min 30 s"         — how long something has been going on
	//   short     "14:05" / "9/18 14:05" — a start time where space is short
	//   full      the local date and time
	type Mode = 'ago' | 'duration' | 'short' | 'full';

	let {
		value,
		mode = 'full',
		...rest
	}: { value: unknown; mode?: Mode } & HTMLAttributes<HTMLElement> = $props();

	const timestamp = $derived(Date.parse(text(value)));
	const valid = $derived(Number.isFinite(timestamp));
	const label = $derived.by(() => {
		switch (mode) {
			case 'ago':
				return formatAgo(value, now());
			case 'duration':
				return formatDuration(value, false, now());
			case 'short':
				return formatShortTime(value, now());
			default:
				return formatDateTime(value);
		}
	});
	const hint = $derived(
		valid ? (mode === 'full' ? formatAgo(value, now()) : formatDateTime(value)) : null
	);
</script>

{#if valid}
	<time datetime={new Date(timestamp).toISOString()} use:tooltip={hint} {...rest}>{label}</time>
{:else}
	<span {...rest}>{DASH}</span>
{/if}
