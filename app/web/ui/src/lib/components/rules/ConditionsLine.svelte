<script lang="ts">
	import { t, tOr } from '../../i18n.svelte';
	import type { ConditionPiece } from '../../ruleRoutes';

	// What a route matches, as it reads: each condition with its values, and the words and brackets
	// that put them together. Nothing reads as all connections.
	interface Props {
		conditions: readonly ConditionPiece[];
	}

	let { conditions }: Props = $props();

	// As many values of a condition as read at a glance; the others are counted.
	const SHOWN_VALUES = 4;
	const valuesOf = (values: readonly string[]): string =>
		values.slice(0, SHOWN_VALUES).join(', ') +
		(values.length > SHOWN_VALUES
			? ' ' + t('routing.moreValues', { count: values.length - SHOWN_VALUES })
			: '');
</script>

{#each conditions as piece, at (at)}
	{#if 'op' in piece}
		<span class="text-fg-subtle" data-condition-op={piece.op}>
			{piece.op === 'open' ? '(' : piece.op === 'close' ? ')' : t(`routing.op.${piece.op}`)}
		</span>
	{:else}
		<span class="min-w-0 [overflow-wrap:anywhere]">
			{tOr('routing.kind.' + piece.kind, piece.kind)}
			<span class="font-mono text-fg">{valuesOf(piece.values)}</span>
		</span>
	{/if}
{:else}
	<span>{t('routing.allConnections')}</span>
{/each}
