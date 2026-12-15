<script lang="ts">
	import IconCable from '~icons/lucide/cable';
	import { inspect } from '../../actions/inspect.svelte';
	import { t } from '../../i18n.svelte';

	// The tag of a virtual channel, beside its virtual://name: it opens the channel's card, which
	// names the rules on both ends.
	interface Props {
		name: string;
		// False inside a detail card, which cannot open another.
		interactive?: boolean;
	}

	let { name, interactive = true }: Props = $props();
	const classes =
		'-my-0.5 inline-flex items-center gap-1 rounded-md bg-surface-2 px-1.5 py-0.5 font-sans text-xs leading-4 font-medium text-fg-subtle';
</script>

{#if interactive}
	<button
		type="button"
		class="relative z-10 cursor-help hover:bg-line {classes}"
		aria-label={t('inspect.label', { value: 'virtual://' + name })}
		data-channel-tag={name}
		use:inspect={{ kind: 'channel', name }}
	>
		<IconCable class="size-3" aria-hidden="true" />{t('inspect.channel')}
	</button>
{:else}
	<span class={classes}><IconCable class="size-3" aria-hidden="true" />{t('inspect.channel')}</span>
{/if}
