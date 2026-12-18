<script lang="ts">
	import { tick } from 'svelte';
	import IconPlus from '~icons/lucide/plus';
	import IconX from '~icons/lucide/x';
	import { countryName, flagOf } from '../../geo';
	import { i18n, t, tOr } from '../../i18n.svelte';
	import { settingsRoute } from '../../routes';
	import type { DraftErrors } from '../../ruleEditor';
	import {
		choicesOf,
		chosenValues,
		hasValue,
		LIST_KIND,
		newCondition,
		PICKER_FROM,
		routeKinds,
		toggleValue,
		unusedKind,
		type ConditionDraft,
		type RouteDraft
	} from '../../ruleRoutes';
	import type { Routing } from '../../types';
	import Button from '../ui/Button.svelte';
	import HelpTip from '../ui/HelpTip.svelte';
	import IconButton from '../ui/IconButton.svelte';
	import ValuePicker, { type PickerOption } from '../ui/ValuePicker.svelte';

	// What a route matches: the conditions a connection has to meet, all of them, one kind of
	// condition a row with the values any of which will do. A route keeps one: without any it would
	// be the branch of the connections no route matches, which its fork has already.
	interface Props {
		route: RouteDraft;
		// The errors of the conditions are read from routeValues, keyed by ConditionDraft.id; editing
		// a row clears its own.
		errors: DraftErrors;
		// The kinds the server has; null offers those this interface knows.
		routing: Routing | null;
		// The names of the lists of the configuration.
		lists: readonly string[];
	}

	let { route = $bindable(), errors = $bindable(), routing, lists }: Props = $props();

	// What is typed for the kinds whose values are written.
	const PLACEHOLDERS: Record<string, string> = {
		domain: 'example.com, *.example.org',
		geoip: 'cn, private',
		ip: '10.0.0.0/8, 2001:db8::/32',
		asn: '13335, AS15169',
		port: '443, 8000-8999',
		source: '192.168.1.0/24'
	};

	const kinds = $derived(routeKinds(routing));
	const routeId = $derived(`route-${route.id}`);
	const conditionId = (condition: ConditionDraft) => `route-condition-${condition.id}`;
	const kindLabel = (name: string) => tOr('routing.kind.' + name, name);
	const valueError = (condition: ConditionDraft) => errors.routeValues?.[condition.id];
	const clearValue = (condition: ConditionDraft) => {
		if (errors.routeValues) delete errors.routeValues[condition.id];
	};

	// The kinds a condition can be: its own, and those the route does not match by yet.
	const kindsFor = (condition: ConditionDraft) => {
		const offered = kinds.filter(
			(kind) =>
				kind.name === condition.kind || !route.conditions.some((other) => other.kind === kind.name)
		);
		return offered.some((kind) => kind.name === condition.kind)
			? offered
			: [{ name: condition.kind }, ...offered];
	};

	// The values a condition is chosen from; null for a kind whose values are typed.
	const choicesFor = (condition: ConditionDraft): string[] | null =>
		choicesOf(
			kinds.find((kind) => kind.name === condition.kind),
			condition.kind,
			lists
		);

	// The few choices of a kind, those the condition already has that are none of them after them: a
	// list that is gone stays visible, to be taken out.
	const chipsFor = (condition: ConditionDraft, choices: readonly string[]): string[] => [
		...choices,
		...chosenValues(condition, choices).filter((value) => !choices.includes(value))
	];

	// How the many choices of a kind read: a country by its flag and its name in the language of the
	// interface, found by its code too; anything else as it is written.
	function optionsFor(kind: string, choices: readonly string[]): PickerOption[] {
		if (kind !== 'geoip') return choices.map((value) => ({ value, label: value }));
		const language = i18n.language;
		const options = choices.map((value): PickerOption => {
			const code = value.toUpperCase();
			if (!/^[A-Z]{2}$/.test(code)) return { value, label: tOr('routing.geo.' + value, value) };
			return { value, label: `${flagOf(code)} ${countryName(code, language)}`, code };
		});
		// The values that are no country first, then the countries by name.
		const collator = new Intl.Collator(language === 'zh' ? 'zh-CN' : language);
		const named = (option: PickerOption) => option.label.replace(/^\S+\s/, '');
		return options.sort(
			(a, b) => Number(!!a.code) - Number(!!b.code) || collator.compare(named(a), named(b))
		);
	}

	async function focus(id: string) {
		await tick();
		document.getElementById(id)?.focus();
	}

	function addCondition() {
		const kind = unusedKind(route, kinds);
		if (kind === null) return;
		const condition = newCondition(kind);
		route.conditions.push(condition);
		void focus(conditionId(condition) + '-kind');
	}

	function removeCondition(index: number) {
		const [condition] = route.conditions.splice(index, 1);
		clearValue(condition);
		void focus(routeId + '-add-condition');
	}

	// Another kind takes other values: those of the one before are not its own.
	function changeKind(condition: ConditionDraft) {
		condition.value = '';
		clearValue(condition);
	}
</script>

<div data-route-conditions>
	<p class="field-label flex items-baseline gap-1">
		<span>{t('routing.when')}</span>
		<HelpTip
			concept={t('routing.when')}
			text={t('routing.valuesHint') + ' ' + t('routing.sniffHint')}
		/>
	</p>
	{#if !route.conditions.length}
		<p class="mb-2 text-xs text-fg-muted" data-route-any>{t('routing.any')}</p>
	{/if}
	<div class="space-y-2">
		{#each route.conditions as condition, position (condition.id)}
			{@const error = valueError(condition)}
			{@const choices = choicesFor(condition)}
			{@const ordinal = position + 1}
			<div data-condition={condition.kind}>
				<!-- One row from the small breakpoint up; below it the values take a row of their own. -->
				<div
					class="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-1.5 sm:grid-cols-[minmax(9rem,auto)_minmax(0,1fr)_auto]"
				>
					<select
						id="{conditionId(condition)}-kind"
						class="input"
						aria-label={t('routing.kind', { number: ordinal })}
						bind:value={condition.kind}
						onchange={() => changeKind(condition)}
						aria-invalid={error && choices ? true : undefined}
						aria-describedby={error && choices ? `${conditionId(condition)}-error` : undefined}
					>
						{#each kindsFor(condition) as kind (kind.name)}
							<option value={kind.name}>{kindLabel(kind.name)}</option>
						{/each}
					</select>
					{#if choices && choices.length > PICKER_FROM}
						<div class="order-3 col-span-2 min-w-0 sm:order-none sm:col-span-1">
							<ValuePicker
								id="{conditionId(condition)}-value"
								label={t('routing.values', { number: ordinal })}
								options={optionsFor(condition.kind, choices)}
								selected={chosenValues(condition, choices)}
								ontoggle={(value) => {
									toggleValue(condition, value);
									clearValue(condition);
								}}
								invalid={!!error}
								describedby={error ? `${conditionId(condition)}-error` : undefined}
							/>
						</div>
					{:else if choices}
						<div
							class="order-3 col-span-2 flex min-h-8 min-w-0 flex-wrap items-center gap-1.5 sm:order-none sm:col-span-1"
							role="group"
							aria-label={t('routing.values', { number: ordinal })}
							aria-describedby={error ? `${conditionId(condition)}-error` : undefined}
						>
							{#each chipsFor(condition, choices) as choice (choice)}
								<label
									class="inline-flex cursor-pointer items-center gap-1.5 rounded-md border border-line px-2 py-1 font-mono text-xs"
								>
									<input
										type="checkbox"
										class="size-3.5 accent-accent"
										checked={hasValue(condition, choice)}
										onchange={() => {
											toggleValue(condition, choice);
											clearValue(condition);
										}}
									/>
									{choice}
								</label>
							{/each}
							{#if condition.kind === LIST_KIND}
								{#if !choices.length}
									<span class="text-xs text-fg-muted">{t('routing.noLists')}</span>
								{/if}
								<a href={settingsRoute('lists')} class="text-xs text-link hover:underline">
									{t('routing.manageLists')}
								</a>
							{/if}
						</div>
					{:else}
						<input
							id="{conditionId(condition)}-value"
							class="input order-3 col-span-2 min-w-0 font-mono text-[13px] sm:order-none sm:col-span-1"
							type="text"
							bind:value={condition.value}
							oninput={() => clearValue(condition)}
							placeholder={PLACEHOLDERS[condition.kind] ?? ''}
							aria-label={t('routing.values', { number: ordinal })}
							aria-invalid={error ? true : undefined}
							aria-describedby={error ? `${conditionId(condition)}-error` : undefined}
							spellcheck="false"
							autocomplete="off"
							autocapitalize="none"
						/>
					{/if}
					<IconButton
						label={t('routing.removeCondition')}
						disabled={route.conditions.length === 1}
						onclick={() => removeCondition(position)}
					>
						<IconX class="size-4" aria-hidden="true" />
					</IconButton>
				</div>
				{#if error}
					<p id="{conditionId(condition)}-error" class="mt-1 text-xs text-danger">
						{t(error)}
					</p>
				{/if}
			</div>
		{/each}
	</div>
	<div class="mt-2">
		<Button
			id="{routeId}-add-condition"
			variant="ghost"
			disabled={unusedKind(route, kinds) === null}
			onclick={addCondition}
		>
			<IconPlus class="size-4" aria-hidden="true" />
			{t('routing.addCondition')}
		</Button>
	</div>
</div>
