<script lang="ts">
	import { onDestroy } from 'svelte';
	import IconCheck from '~icons/lucide/check';
	import IconCopy from '~icons/lucide/copy';
	import { t } from '../../i18n.svelte';

	// Copies `value` to the clipboard and says so for a moment.
	interface Props {
		value: string;
	}

	let { value }: Props = $props();
	let copied = $state(false);
	let timer: ReturnType<typeof setTimeout> | undefined;

	async function copy() {
		try {
			await navigator.clipboard.writeText(value);
		} catch {
			return;
		}
		copied = true;
		clearTimeout(timer);
		timer = setTimeout(() => (copied = false), 1_500);
	}

	onDestroy(() => clearTimeout(timer));
</script>

<button
	type="button"
	class="icon-btn size-6 shrink-0"
	aria-label={copied ? t('inspect.copied') : t('inspect.copy')}
	title={copied ? t('inspect.copied') : t('inspect.copy')}
	data-copy
	onclick={copy}
>
	{#if copied}
		<IconCheck class="size-3.5 text-running" aria-hidden="true" />
	{:else}
		<IconCopy class="size-3.5" aria-hidden="true" />
	{/if}
</button>
