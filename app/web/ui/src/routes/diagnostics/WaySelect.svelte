<script lang="ts" module>
	import { activeRule, takersOf, type ViaEntry } from '../../lib/diagnostics';
	import { t } from '../../lib/i18n.svelte';
	import { status } from '../../lib/status.svelte';

	const TAKER_LABELS = {
		transparent_proxy: 'transparentProxy',
		system_proxy: 'systemProxy'
	} as const;

	// The other processes, with what takes their traffic now.
	function processName(): string {
		const takers = takersOf(status.data);
		if (takers.length === 0) return t('probeProcessUntaken');
		return t('probeProcessTaken', {
			by: takers
				.map(({ mode, rule }) => `${t(TAKER_LABELS[mode])} → ${rule}`)
				.join(t('listSeparator'))
		});
	}

	// A way by its name and what it is.
	export const wayName = (entry: ViaEntry): string =>
		entry.kind === 'direct'
			? t('probeDirect')
			: entry.kind === 'process'
				? processName()
				: t(entry.kind === 'rule' ? 'probeRuleNamed' : 'probeNodeNamed', { name: entry.name });

	// The one way a check goes through: the rule the traffic of this machine goes through, else the first rule or
	// node, until another is chosen. The other processes are never the way until chosen: with nothing to take their
	// traffic, that would ask directly.
	export function useWayPick(entries: () => readonly ViaEntry[]) {
		let key = $state('');
		const active = $derived(activeRule(status.data?.modes));
		$effect(() => {
			const list = entries();
			if (key || list.length === 0) return;
			key =
				(
					list.find((entry) => entry.kind === 'rule' && entry.name === active) ??
					list.find((entry) => entry.kind === 'rule' || entry.kind === 'node') ??
					list.find((entry) => entry.kind === 'direct')
				)?.key ?? '';
		});
		return {
			get key() {
				return key;
			},
			set key(next: string) {
				key = next;
			},
			get active() {
				return active;
			},
			get way() {
				return entries().find((entry) => entry.key === key) ?? null;
			}
		};
	}
</script>

<script lang="ts">
	import type { HTMLSelectAttributes } from 'svelte/elements';

	interface Props extends HTMLSelectAttributes {
		label: string;
		entries: readonly ViaEntry[];
		pick: ReturnType<typeof useWayPick>;
	}

	let { label, entries, pick, ...rest }: Props = $props();
	// Who makes the requests: JumpWay, whose own connections no capture takes, or, as it were, any other process.
	const groups = $derived([
		{ label: t('probeByJumpWay'), entries: entries.filter((entry) => entry.kind !== 'process') },
		{ label: t('probeByProcess'), entries: entries.filter((entry) => entry.kind === 'process') }
	]);
</script>

<label class="block">
	<span class="field-label">{label}</span>
	<select class="input w-auto max-w-full" bind:value={pick.key} {...rest}>
		{#each groups as group (group.label)}
			{#if group.entries.length}
				<optgroup label={group.label}>
					{#each group.entries as entry (entry.key)}
						<option value={entry.key}>
							{wayName(entry)}{entry.kind === 'rule' && entry.name === pick.active
								? ' · ' + t('probeInUse')
								: ''}
						</option>
					{/each}
				</optgroup>
			{/if}
		{/each}
	</select>
	{#if pick.way?.kind === 'process'}
		<span class="mt-1 block max-w-prose text-xs text-fg-muted" data-way-hint
			>{t('probeProcessHint')}</span
		>
	{/if}
</label>
