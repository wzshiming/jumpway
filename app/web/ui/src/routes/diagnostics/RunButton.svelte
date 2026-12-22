<script lang="ts">
	import IconPlay from '~icons/lucide/play';
	import IconSquare from '~icons/lucide/square';
	import Button from '../../lib/components/ui/Button.svelte';
	import { t } from '../../lib/i18n.svelte';

	// The button that runs a whole test, and stops it while it runs.
	interface Props {
		running: boolean;
		disabled?: boolean;
		label?: string;
		onclick: () => void;
		onstop: () => void;
	}

	let { running, disabled = false, label = t('testAll'), onclick, onstop }: Props = $props();
</script>

<Button
	variant={running ? 'secondary' : 'primary'}
	disabled={disabled && !running}
	onclick={() => (running ? onstop() : onclick())}
>
	{#if running}
		<IconSquare class="size-4" aria-hidden="true" />
		{t('latencyStop')}
	{:else}
		<IconPlay class="size-4" aria-hidden="true" />
		{label}
	{/if}
</Button>
