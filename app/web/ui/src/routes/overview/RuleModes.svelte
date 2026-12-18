<script lang="ts">
	import type { Component } from 'svelte';
	import type { SvelteHTMLElements } from 'svelte/elements';
	import IconComputer from '~icons/lucide/computer';
	import IconEthernetPort from '~icons/lucide/ethernet-port';
	import IconSplit from '~icons/lucide/split';
	import { tooltip } from '../../lib/actions/tooltip.svelte';
	import { t, type MessageKey } from '../../lib/i18n.svelte';
	import { list } from '../../lib/list';
	import { modeRun, modeSwitch, type ModeEntry, type ModeState } from '../../lib/modes.svelte';
	import type { ModeName, RuleStatus } from '../../lib/types';

	// The proxy modes this rule can carry, as the tray's menu offers them: an icon toggle each in
	// the card's footer, before its actions, pressed while the mode runs through this rule. Pressing
	// one moves the mode here from any other rule (TUN and TPROXY share one capture, so turning one
	// on turns the other off); pressing it again turns it off. The tray and every page then show
	// the change. A pressed toggle's dot tells how the mode runs, its tooltip what it runs on;
	// being switched here, it shows as starting until the status says.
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

	// TUN and TPROXY as the settings' sidebar shows them.
	const ICONS: Record<ModeName, Component<SvelteHTMLElements['svg']>> = {
		'system-proxy': IconComputer,
		tun: IconEthernetPort,
		tproxy: IconSplit
	};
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

	// What pressing the toggle does, and how the mode runs while it is pressed: on what, for a
	// capture that is up.
	function tip(entry: ModeEntry, pressed: boolean, state: ModeState, detail: string): string {
		const mode = t(entry.label);
		if (pressed) {
			const how = t(STATE[state]) + (detail ? ' \u00b7 ' + detail : '');
			return t('modeTurnOff', { mode, state: how });
		}
		const other = otherCapture(entry);
		return other
			? t('modeTurnOnInstead', { mode, other: t(other.label) })
			: t('modeTurnOn', { mode });
	}
</script>

{#if offered.length}
	<span role="group" aria-label={t('modes')} class="flex items-center gap-0.5" data-rule-modes>
		{#each offered as entry (entry.name)}
			{@const run = modeRun(entry.name, entry.mode, rules)}
			{@const pending = modeSwitch.pending(entry.name)}
			{@const here = run.rule === rule}
			{@const pressed = pending === undefined ? here : pending === rule}
			{@const state = pending === rule ? 'starting' : here ? run.state : 'off'}
			{@const detail =
				here && run.state === 'on' && entry.name !== 'system-proxy' ? run.detail : ''}
			{@const Icon = ICONS[entry.name]}
			<button
				type="button"
				class="icon-btn relative"
				aria-label={t(entry.label)}
				aria-pressed={pressed}
				disabled={pending !== undefined}
				aria-busy={pending === rule || undefined}
				data-mode={entry.name}
				data-state={state}
				data-detail={detail || undefined}
				use:tooltip={tip(entry, pressed, state, detail)}
				onclick={() => void modeSwitch.select(entry.name, pressed ? '' : rule)}
			>
				<Icon class="size-4" aria-hidden="true" />
				{#if pressed}
					<span
						class="absolute top-0.5 right-0.5 size-1.5 rounded-full {DOT[state]}"
						aria-hidden="true"
						data-mode-dot
					></span>
				{/if}
			</button>
		{/each}
	</span>
	<span class="mx-1 h-5 w-px bg-line" aria-hidden="true"></span>
{/if}
