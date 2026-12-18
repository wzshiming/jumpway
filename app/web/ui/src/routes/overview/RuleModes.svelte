<script lang="ts">
	import { tooltip } from '../../lib/actions/tooltip.svelte';
	import HelpTip from '../../lib/components/ui/HelpTip.svelte';
	import { t, type MessageKey } from '../../lib/i18n.svelte';
	import { list } from '../../lib/list';
	import { modeRun, modeSwitch, type ModeEntry, type ModeState } from '../../lib/modes.svelte';
	import type { RuleStatus } from '../../lib/types';

	// The proxy modes this rule can carry, as the tray's menu offers them: a toggle each, pressed
	// while the mode runs through this rule. Pressing one moves the mode here from any other rule
	// (TUN and TPROXY share one capture, so turning one on turns the other off); pressing it again
	// turns it off. The tray and every page then show the change. Being switched here, a mode shows
	// as starting until the status says how it runs. One row: a long interface name truncates.
	interface Props {
		rule: string;
		// The modes JumpWay offers, with the rule each runs from.
		modes: readonly ModeEntry[];
		// The runtime entries of the rules, for how a mode runs.
		rules: readonly RuleStatus[];
	}

	let { rule, modes, rules }: Props = $props();

	// The modes that can run through this rule, and any that does though it no longer could.
	const offered = $derived(
		modes.filter((entry) => entry.mode.rule === rule || list(entry.mode.rules).includes(rule))
	);

	// What the modes are, then each this rule offers.
	const help = $derived([t('help.modes'), ...offered.map((entry) => t(entry.help))].join(' '));

	const DOT: Record<ModeState, string> = {
		off: 'bg-unknown',
		on: 'bg-running',
		starting: 'bg-warning',
		failed: 'bg-danger'
	};
	const STATE: Record<ModeState, MessageKey> = {
		off: 'modeOff',
		on: 'modeOn',
		starting: 'modeStarting',
		failed: 'modeFailed'
	};

	// The capture TUN and TPROXY share: the other one, where it runs.
	function otherCapture(entry: ModeEntry): ModeEntry | undefined {
		if (entry.name === 'system-proxy') return undefined;
		return modes.find(
			(other) => other.name !== entry.name && other.name !== 'system-proxy' && other.mode.rule
		);
	}

	// What pressing the toggle does, and how the mode runs while it is pressed.
	function tip(entry: ModeEntry, pressed: boolean, state: ModeState): string {
		const mode = t(entry.label);
		if (pressed) return t('modeTurnOff', { mode, state: t(STATE[state]) });
		const other = otherCapture(entry);
		return other
			? t('modeTurnOnInstead', { mode, other: t(other.label) })
			: t('modeTurnOn', { mode });
	}
</script>

{#if offered.length}
	<div role="group" aria-label={t('modes')} class="flex min-w-0 items-center gap-1" data-rule-modes>
		{#each offered as entry (entry.name)}
			{@const run = modeRun(entry.name, entry.mode, rules)}
			{@const pending = modeSwitch.pending(entry.name)}
			{@const here = run.rule === rule}
			{@const pressed = pending === undefined ? here : pending === rule}
			{@const state = pending === rule ? 'starting' : here ? run.state : 'off'}
			{@const detail =
				here && run.state === 'on' && entry.name !== 'system-proxy' ? run.detail : ''}
			<button
				type="button"
				class="inline-flex h-6 min-w-0 items-center gap-1 rounded-full border border-line px-1.5 text-xs whitespace-nowrap text-fg-muted transition-colors hover:border-line-strong hover:text-fg disabled:opacity-60 aria-pressed:border-accent/40 aria-pressed:bg-accent-soft aria-pressed:text-accent"
				aria-pressed={pressed}
				disabled={pending !== undefined}
				aria-busy={pending === rule || undefined}
				data-mode={entry.name}
				data-state={state}
				use:tooltip={tip(entry, pressed, state)}
				onclick={() => void modeSwitch.select(entry.name, pressed ? '' : rule)}
			>
				{#if pressed}
					<span class="size-1.5 shrink-0 rounded-full {DOT[state]}" aria-hidden="true"></span>
				{/if}
				<span class="shrink-0">{t(entry.label)}</span>
				{#if detail}
					<span class="truncate font-mono text-[11px]" data-mode-detail>{detail}</span>
				{/if}
			</button>
		{/each}
		<span class="shrink-0"><HelpTip concept={t('modes')} text={help} /></span>
	</div>
{/if}
