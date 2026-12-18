<script lang="ts">
	import Address from '../inspect/Address.svelte';
	import HelpTip from '../ui/HelpTip.svelte';
	import { tooltip } from '../../actions/tooltip.svelte';
	import { redactCredentials } from '../../format';
	import { t } from '../../i18n.svelte';
	import { sidebar } from '../../sidebar.svelte';
	import {
		killSwitch,
		killSwitchError,
		killSwitchLabel,
		killSwitchState,
		offeredKillSwitch
	} from '../../killSwitch.svelte';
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
	const KILL_SWITCH_ID = 'runtime-kill-switch';

	const KILL_SWITCH_TEXT = {
		off: 'text-fg-muted',
		on: 'text-fg-muted',
		blocking: 'text-warning',
		failed: 'text-danger'
	} as const;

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
	// The kill switch beside them, as the tray shows it.
	const kill = $derived(offeredKillSwitch(status.data));
	const killState = $derived(kill ? killSwitchState(kill) : 'off');
	const killLabel = $derived(kill ? killSwitchLabel(kill) : '');
	const killError = $derived(kill ? killSwitchError(kill) : '');
	const killDetail = $derived(
		kill?.enabled
			? `${t('killSwitch')}: ${killLabel}` + (killError ? ` \u00b7 ${killError}` : '')
			: ''
	);
	const details = $derived(
		[address, ...modes.map((mode) => `${mode.label}: ${mode.value}`), killDetail, error]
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
		{#if kill}
			<div class="mt-1.5 flex min-w-0 items-center gap-1.5 text-xs" data-kill-switch>
				<label for={KILL_SWITCH_ID} class="shrink-0 text-fg-subtle">{t('killSwitch')}</label>
				<HelpTip concept={t('killSwitch')} text={t('help.killSwitch')} />
				<span class="min-w-0 flex-1 truncate {KILL_SWITCH_TEXT[killState]}" data-state={killState}>
					{killLabel}
				</span>
				<!-- preventDefault keeps the switch on the stored setting until the write is answered. -->
				<input
					id={KILL_SWITCH_ID}
					type="checkbox"
					role="switch"
					class="switch"
					checked={kill.enabled}
					disabled={killSwitch.pending !== undefined}
					aria-busy={killSwitch.pending !== undefined || undefined}
					onclick={(event) => {
						event.preventDefault();
						void killSwitch.set(!kill.enabled);
					}}
				/>
			</div>
			{#if killError}
				<p
					class="mt-0.5 line-clamp-2 text-xs break-words text-danger"
					data-kill-switch-error
					use:tooltip={killError}
				>
					{killError}
				</p>
			{/if}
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
