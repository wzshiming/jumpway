<script lang="ts">
	import { t, tOr } from '../../i18n.svelte';
	import { actionTarget, HERE, routeActions, ruleOf, ruleTarget, WAY } from '../../ruleRoutes';
	import type { Routing } from '../../types';

	// How the connections of a branch of a fork go on: every way on in sight, the one through more
	// hops first, and what the chosen one does under them.
	interface Props {
		// Names the controls: <id>-target-<target>.
		id: string;
		// HERE, WAY, actionTarget(action) or ruleTarget(name), as RouteDraft.target.
		target: string;
		// The messages that say what each does: this, then the name of the way on.
		hints: 'routing.target.' | 'routing.rest.';
		// The actions the server has; null offers those this interface knows.
		routing: Routing | null;
		// The proxy rules the connections can be handed to; with none, and none chosen, that is not
		// offered.
		rules?: readonly string[];
		onchoose: (target: string) => void;
	}

	let { id, target, hints, routing, rules = [], onchoose }: Props = $props();

	const RULE = 'rule';
	// The rule chosen, kept in the choices when the configuration no longer has it.
	const chosen = $derived(ruleOf(target));
	const ruleChoices = $derived(
		chosen !== null && !rules.includes(chosen) ? [chosen, ...rules] : rules
	);
	const targets = $derived([
		{ value: WAY, name: WAY },
		{ value: HERE, name: HERE },
		...routeActions(routing).map((action) => ({ value: actionTarget(action), name: action })),
		...(ruleChoices.length
			? [{ value: chosen !== null ? target : ruleTarget(ruleChoices[0]), name: RULE }]
			: [])
	]);
	const name = $derived(targets.find((entry) => entry.value === target)?.name ?? target);
</script>

<fieldset data-route-target={chosen !== null ? RULE : target}>
	<legend class="field-label">{t('routing.then')}</legend>
	<div class="segment h-auto min-h-8 flex-wrap">
		{#each targets as entry (entry.name)}
			<label class="min-h-7">
				<input
					id="{id}-target-{entry.name === RULE ? RULE : entry.value}"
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
	{#if chosen !== null}
		<label class="mt-2 block max-w-xs">
			<span class="field-label">{t('routing.ruleChoice')}</span>
			<select
				id="{id}-rule"
				class="input"
				value={chosen}
				onchange={(event) => onchoose(ruleTarget(event.currentTarget.value))}
				data-route-rule
			>
				{#each ruleChoices as rule (rule)}
					<option value={rule}>{rule}</option>
				{/each}
			</select>
		</label>
	{/if}
	<p id="{id}-target-hint" class="mt-1 text-xs text-fg-muted">{tOr(hints + name, name)}</p>
</fieldset>
