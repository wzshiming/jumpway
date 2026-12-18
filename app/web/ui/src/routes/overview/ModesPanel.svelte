<script lang="ts">
	import HelpTip from '../../lib/components/ui/HelpTip.svelte';
	import { t, type MessageKey } from '../../lib/i18n.svelte';
	import { list } from '../../lib/list';
	import {
		modeRun,
		modeSwitch,
		offeredModes,
		runtimeRules,
		type ModeState
	} from '../../lib/modes.svelte';
	import { status } from '../../lib/status.svelte';

	// The proxy modes the tray offers, which this page shows and switches the same: the system
	// proxy, TUN and TPROXY, each with the rule it runs from and how it is doing.
	const modes = $derived(offeredModes(status.data));
	const rules = $derived(runtimeRules(status.data));

	const DOT: Record<ModeState, string> = {
		off: 'bg-unknown',
		on: 'bg-running',
		starting: 'bg-warning',
		failed: 'bg-danger'
	};
	const LABEL: Record<ModeState, MessageKey> = {
		off: 'modeOff',
		on: 'modeOn',
		starting: 'modeStarting',
		failed: 'modeFailed'
	};
</script>

{#if modes.length}
	<!-- @container: a column per mode once the content beside the sidebar is 42rem wide. -->
	<section class="@container border-b border-line py-5" aria-labelledby="modes-title" data-modes>
		<h2 id="modes-title" class="flex items-center gap-1 text-xs text-fg-muted">
			{t('modes')}
			<HelpTip concept={t('modes')} text={t('help.modes')} />
		</h2>
		<div class="mt-2 grid gap-x-6 gap-y-4 @2xl:grid-cols-3">
			{#each modes as entry (entry.name)}
				{@const run = modeRun(entry.name, entry.mode, rules)}
				{@const pending = modeSwitch.pending(entry.name)}
				{@const id = 'mode-' + entry.name}
				<div class="flex min-w-0 flex-col gap-1.5" data-mode={entry.name} data-state={run.state}>
					<span class="flex items-center gap-1 text-sm font-medium">
						<label for={id}>{t(entry.label)}</label>
						<HelpTip concept={t(entry.label)} text={t(entry.help)} />
					</span>
					<select
						{id}
						class="input"
						value={pending ?? run.rule}
						disabled={pending !== undefined}
						aria-busy={pending !== undefined || undefined}
						aria-label={t('modeRuleFor', { mode: t(entry.label) })}
						onchange={(event) => void modeSwitch.select(entry.name, event.currentTarget.value)}
					>
						<option value="">{t('modeOff')}</option>
						{#each list(entry.mode.rules) as rule (rule)}
							<option value={rule}>{rule}</option>
						{/each}
					</select>
					<p class="flex min-w-0 items-center gap-1.5 text-xs text-fg-muted" data-mode-state>
						<span class="size-1.5 shrink-0 rounded-full {DOT[run.state]}" aria-hidden="true"></span>
						<span class="shrink-0">{t(LABEL[run.state])}</span>
						{#if run.detail && run.state !== 'failed'}
							<span class="truncate font-mono text-[12px]">{run.detail}</span>
						{/if}
					</p>
					{#if run.state === 'failed'}
						<p class="line-clamp-2 text-xs break-words text-danger" data-mode-error>{run.detail}</p>
					{/if}
				</div>
			{/each}
		</div>
	</section>
{/if}
