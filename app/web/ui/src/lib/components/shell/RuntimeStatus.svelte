<script lang="ts">
	import Address from '../inspect/Address.svelte';
	import { tooltip } from '../../actions/tooltip.svelte';
	import { redactCredentials } from '../../format';
	import { t } from '../../i18n.svelte';
	import { sidebar } from '../../sidebar.svelte';
	import { modeLabel, offeredModes, runtimeRules } from '../../modes.svelte';
	import { runtimeState, status } from '../../status.svelte';

	interface Props {
		compact?: boolean;
	}

	let { compact = false }: Props = $props();

	const DOT = {
		running: 'bg-running',
		stopped: 'bg-danger',
		unknown: 'bg-unknown'
	} as const;

	const DETAILS_ID = 'runtime-details';

	const runtime = $derived(runtimeState());
	const label = $derived(t(runtime === 'unknown' ? 'checking' : runtime));
	const address = $derived(status.data?.address ?? '');
	const error = $derived(status.data?.error ? redactCredentials(status.data.error) : '');
	const heading = $derived(`${t('runtime')}: ${label}`);
	// The proxy modes, as the tray's tooltip lists them.
	const modes = $derived(
		offeredModes(status.data).map((entry) => ({
			name: entry.name,
			label: t(entry.label),
			value: modeLabel(entry.name, entry.mode, runtimeRules(status.data))
		}))
	);
	const details = $derived(
		[address, ...modes.map((mode) => `${mode.label}: ${mode.value}`), error]
			.filter(Boolean)
			.join('\n')
	);

	// The expanded column's error is clicked open per text: a new error starts clamped again.
	let expanded = $state(false);
	$effect(() => {
		void error;
		expanded = false;
	});
</script>

{#if compact}
	<div class="flex justify-center border-y border-line px-2 py-2">
		<button
			type="button"
			class="icon-btn"
			data-state={runtime}
			aria-label={heading}
			aria-describedby={details ? DETAILS_ID : undefined}
			use:tooltip={details ? heading + '\n' + details : heading}
			onclick={() => sidebar.set(false)}
		>
			<span class="size-2.5 rounded-full {DOT[runtime]}" aria-hidden="true"></span>
		</button>
		{#if details}
			<span id={DETAILS_ID} class="sr-only">{details}</span>
		{/if}
	</div>
{:else}
	<div class="border-y border-line px-4 py-3">
		<p class="text-xs text-fg-subtle">{t('runtime')}</p>
		<p class="mt-1 flex items-center gap-2 text-sm font-medium" data-state={runtime}>
			<span class="size-2 shrink-0 rounded-full {DOT[runtime]}" aria-hidden="true"></span>
			{label}
		</p>
		{#if address}
			<p class="mt-1 text-xs text-fg-muted"><Address {address} data-runtime-address /></p>
		{/if}
		{#if modes.length}
			<dl class="mt-1.5 space-y-0.5 text-xs" data-runtime-modes>
				{#each modes as mode (mode.name)}
					<div class="flex min-w-0 gap-1.5">
						<dt class="shrink-0 text-fg-subtle">{mode.label}</dt>
						<dd class="truncate text-fg-muted" data-mode={mode.name}>
							{mode.value}
						</dd>
					</div>
				{/each}
			</dl>
		{/if}
		{#if error}
			<button
				type="button"
				class="mt-1 w-full text-left text-xs break-words text-danger {expanded
					? 'block'
					: 'line-clamp-3'}"
				aria-expanded={expanded}
				data-runtime-error
				use:tooltip={t(expanded ? 'collapse' : 'expand')}
				onclick={() => (expanded = !expanded)}
			>
				{error}
			</button>
		{/if}
	</div>
{/if}
