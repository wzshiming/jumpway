<script lang="ts">
	import { t, tOr } from '../../i18n.svelte';
	import { actionTarget, HERE, routeActions, WAY } from '../../ruleRoutes';
	import type { Routing } from '../../types';

	// How the connections of a branch of a fork go on: every way on in sight, the one through more
	// hops first, and what the chosen one does under them.
	interface Props {
		// Names the controls: <id>-target-<target>.
		id: string;
		// HERE, WAY or actionTarget(action), as RouteDraft.target.
		target: string;
		// The messages that say what each does: this, then the name of the way on.
		hints: 'routing.target.' | 'routing.rest.';
		// The actions the server has; null offers those this interface knows.
		routing: Routing | null;
		onchoose: (target: string) => void;
	}

	let { id, target, hints, routing, onchoose }: Props = $props();

	const targets = $derived([
		{ value: WAY, name: WAY },
		{ value: HERE, name: HERE },
		...routeActions(routing).map((action) => ({ value: actionTarget(action), name: action }))
	]);
	const name = $derived(targets.find((entry) => entry.value === target)?.name ?? target);
</script>

<fieldset data-route-target={target}>
	<legend class="field-label">{t('routing.then')}</legend>
	<div class="segment h-auto min-h-8 flex-wrap">
		{#each targets as entry (entry.value)}
			<label class="min-h-7">
				<input
					id="{id}-target-{entry.value}"
					type="radio"
					name="{id}-target"
					value={entry.value}
					checked={entry.value === target}
					onchange={() => onchoose(entry.value)}
					aria-describedby="{id}-target-hint"
				/>
				{tOr('routing.choice.' + entry.name, entry.name)}
			</label>
		{/each}
	</div>
	<p id="{id}-target-hint" class="mt-1 text-xs text-fg-muted">{tOr(hints + name, name)}</p>
</fieldset>
