<script lang="ts" generics="T">
	import { onDestroy, type Snippet } from 'svelte';
	import IconLoader from '~icons/lucide/loader-circle';
	import HelpTip from './HelpTip.svelte';
	import { errorMessage, isAborted } from '../../api';
	import { t } from '../../i18n.svelte';
	import Button from './Button.svelte';

	interface Props {
		id: string;
		title: string;
		help: string;
		// The draft as the form holds it; a result explained from another draft is marked stale.
		snapshot: string;
		// Explains the draft, or returns null when the draft does not read, the form marking why.
		run: (signal: AbortSignal) => Promise<T> | null;
		disabled?: boolean;
		children: Snippet<[T]>;
	}

	let { id, title, help, snapshot, run, disabled = false, children }: Props = $props();

	let result = $state<{ value: T; snapshot: string } | null>(null);
	// Why the last request failed; worded when shown, in the language shown.
	let failed = $state.raw<{ reason: unknown } | null>(null);
	const failure = $derived(failed && errorMessage(failed.reason));
	let pending = $state(false);
	let controller: AbortController | null = null;

	async function explain() {
		controller?.abort();
		const current = new AbortController();
		const from = snapshot;
		const promise = run(current.signal);
		if (!promise) return;
		controller = current;
		pending = true;
		failed = null;
		try {
			result = { value: await promise, snapshot: from };
		} catch (reason) {
			if (isAborted(reason)) return;
			result = null;
			failed = { reason };
		} finally {
			if (controller === current) {
				controller = null;
				pending = false;
			}
		}
	}

	onDestroy(() => controller?.abort());
</script>

<section class="mt-5 border-t border-line pt-4" aria-labelledby="{id}-heading" data-explain={id}>
	<div class="flex flex-wrap items-center gap-x-3 gap-y-2">
		<h3 class="flex items-center gap-1.5 text-sm font-medium text-fg">
			<span id="{id}-heading">{title}</span>
			<HelpTip concept={title} text={help} />
		</h3>
		<Button variant="secondary" disabled={disabled || pending} onclick={() => void explain()}>
			{#if pending}
				<IconLoader class="size-4 motion-safe:animate-spin" aria-hidden="true" />
			{/if}
			{result ? t('explainAgain') : t('explainRun')}
		</Button>
	</div>
	<div aria-live="polite">
		{#if failure}
			<p role="alert" class="mt-3 text-sm text-danger">{failure}</p>
		{:else if result}
			{#if result.snapshot !== snapshot}
				<p role="status" class="mt-3 text-xs text-warning" data-explain-stale>
					{t('explainStale')}
				</p>
			{/if}
			<div class="mt-3 grid grid-cols-1 gap-3">{@render children(result.value)}</div>
		{/if}
	</div>
</section>
