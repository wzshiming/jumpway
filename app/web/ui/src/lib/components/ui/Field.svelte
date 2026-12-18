<script lang="ts">
	import { tick, type Snippet } from 'svelte';
	import IconReset from '~icons/lucide/rotate-ccw';
	import { tooltip } from '../../actions/tooltip.svelte';
	import { t } from '../../i18n.svelte';
	import HelpTip from './HelpTip.svelte';

	// Wires label, hint and error text to the control rendered by `children`;
	// `hint` and `help` show behind a circled question mark beside the label rather than as text
	// below the control; the hint still describes the control for assistive technology;
	// `onreset`, while `changed`, offers a button at the label's end that puts the default back.
	// `group` labels a group of controls, such as checkboxes, rather than one: `id` is then the
	// group's, which carries the label and hint, and a reset focuses its first control.
	interface Props {
		id: string;
		label: string;
		group?: boolean;
		hint?: string | null;
		help?: string | null;
		error?: string | null;
		optional?: boolean;
		changed?: boolean;
		onreset?: (() => void) | null;
		children: Snippet<[{ describedBy: string | undefined; invalid: boolean }]>;
	}

	let {
		id,
		label,
		group = false,
		hint = null,
		help = null,
		error = null,
		optional = false,
		changed = false,
		onreset = null,
		children
	}: Props = $props();

	const resetLabel = $derived(t('resetField', { field: label }));
	const tip = $derived([hint, help].filter(Boolean).join(' '));

	// The button goes away with the change, so the focus moves to the control it reset.
	async function reset() {
		onreset?.();
		await tick();
		const target = document.getElementById(id);
		(group ? target?.querySelector<HTMLElement>('input, select, textarea') : target)?.focus();
	}

	const labelId = $derived(id + '-label');
	const hintId = $derived(id + '-hint');
	const errorId = $derived(id + '-error');
	const describedBy = $derived(
		[error ? errorId : null, hint ? hintId : null].filter(Boolean).join(' ') || undefined
	);
</script>

<div class="min-w-0">
	<!-- The optional marker sits beside the label so the control's accessible name stays clean. -->
	<div class="field-label flex items-baseline gap-1">
		{#if group}
			<span id={labelId}>{label}</span>
		{:else}
			<label for={id}>{label}</label>
		{/if}
		{#if tip}
			<HelpTip concept={label} text={tip} />
		{/if}
		{#if optional}
			<span class="font-normal text-fg-subtle">{t('optional')}</span>
		{/if}
		{#if onreset && changed}
			<button
				type="button"
				class="ml-auto inline-flex items-center gap-1 self-center rounded text-xs font-normal text-accent hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
				aria-label={resetLabel}
				use:tooltip={resetLabel}
				onclick={reset}
				data-reset
			>
				<IconReset class="size-3" aria-hidden="true" />{t('reset')}
			</button>
		{/if}
	</div>
	{#if group}
		<div {id} role="group" aria-labelledby={labelId} aria-describedby={describedBy}>
			{@render children({ describedBy: undefined, invalid: error !== null })}
		</div>
	{:else}
		{@render children({ describedBy, invalid: error !== null })}
	{/if}
	{#if error}
		<p id={errorId} class="mt-1 text-xs text-danger">{error}</p>
	{/if}
	{#if hint}
		<p id={hintId} class="sr-only">{hint}</p>
	{/if}
</div>
