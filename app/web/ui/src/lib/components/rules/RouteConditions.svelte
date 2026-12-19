<script lang="ts">
	import { tick } from 'svelte';
	import IconPlus from '~icons/lucide/plus';
	import IconX from '~icons/lucide/x';
	import { countryName, flagOf } from '../../geo';
	import { i18n, t, tOr } from '../../i18n.svelte';
	import { LISTS_ROUTE } from '../../routes';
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
		eachCondition,
		newGroup,
		unusedKind,
		type ConditionDraft,
		type GroupDraft,
		type RouteDraft
	} from '../../ruleRoutes';
	import type { Routing } from '../../types';
	import Button from '../ui/Button.svelte';
	import HelpTip from '../ui/HelpTip.svelte';
	import IconButton from '../ui/IconButton.svelte';
	import ValuePicker, { type PickerOption } from '../ui/ValuePicker.svelte';

	// What a route matches: the conditions a connection has to meet, all of them or any of them, one
	// kind of condition a row with the values any of which will do. A condition is turned around by
	// Not, and a group of conditions counts as one, to any depth. A route keeps one condition:
	// without any it would be the branch of the connections no route matches, which its fork has
	// already.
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
		source: '192.168.1.0/24',
		process: 'curl, chrome.exe, /usr/bin/wget'
	};

	const kinds = $derived(routeKinds(routing));
	const routeId = $derived(`route-${route.id}`);
	const conditionId = (condition: ConditionDraft) => `route-condition-${condition.id}`;
	const kindLabel = (name: string) => tOr('routing.kind.' + name, name);
	const valueError = (condition: ConditionDraft) => errors.routeValues?.[condition.id];
	const clearValue = (condition: ConditionDraft) => {
		if (errors.routeValues) delete errors.routeValues[condition.id];
	};

	// The number of each condition with a kind, as they read down, those of the groups among them.
	const ordinals = $derived.by(() => {
		const numbers = new Map<number, number>();
		eachCondition(route, (condition) => {
			if (!condition.group) numbers.set(condition.id, numbers.size + 1);
		});
		return numbers;
	});

	// The kinds a condition can be: its own, and those its group does not match by yet.
	const kindsFor = (group: GroupDraft, condition: ConditionDraft) => {
		const offered = kinds.filter(
			(kind) =>
				kind.name === condition.kind ||
				!group.conditions.some((other) => !other.group && other.kind === kind.name)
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

	const addId = (holder: ConditionDraft | null) =>
		holder ? `${conditionId(holder)}-add-condition` : `${routeId}-add-condition`;

	function addCondition(group: GroupDraft) {
		const kind = unusedKind(group, kinds);
		if (kind === null) return;
		const condition = newCondition(kind);
		group.conditions.push(condition);
		void focus(conditionId(condition) + '-kind');
	}

	// A group starts with one condition to fill in, and asks the other way round than the
	// conditions beside it do: all of them is what those are already.
	function addGroup(group: GroupDraft) {
		const kind = kinds[0]?.name;
		if (kind === undefined) return;
		const condition = newCondition(kind);
		group.conditions.push(newGroup({ any: !group.any, conditions: [condition] }));
		void focus(conditionId(condition) + '-kind');
	}

	function removeCondition(group: GroupDraft, holder: ConditionDraft | null, index: number) {
		const [condition] = group.conditions.splice(index, 1);
		clearValue(condition);
		if (condition.group) eachCondition(condition.group, clearValue);
		void focus(addId(holder));
	}

	// Another kind takes other values: those of the one before are not its own.
	function changeKind(condition: ConditionDraft) {
		condition.value = '';
		clearValue(condition);
	}
</script>

<!-- Turns a condition or a group around: the connections it does not match. -->
{#snippet negate(condition: ConditionDraft, label: string)}
	<button
		type="button"
		id="{conditionId(condition)}-not"
		class="btn h-8 px-2 text-xs aria-pressed:border-accent aria-pressed:bg-accent-soft aria-pressed:text-accent"
		aria-pressed={condition.not}
		aria-label={label}
		data-condition-not
		onclick={() => (condition.not = !condition.not)}
	>
		{t('routing.not')}
	</button>
{/snippet}

<!-- The conditions put together in one place: those of the route, or of a group, which holder is. -->
{#snippet conditions(group: GroupDraft, holder: ConditionDraft | null)}
	{#if group.conditions.length > 1 || holder}
		<div class="mb-2 flex flex-wrap items-center gap-1.5">
			{#if holder}
				{@render negate(holder, t('routing.notGroup'))}
			{/if}
			<select
				id="{holder ? conditionId(holder) : routeId}-combine"
				class="input w-auto"
				aria-label={t('routing.combine')}
				data-condition-combine
				value={group.any ? 'or' : 'and'}
				onchange={(event) => (group.any = event.currentTarget.value === 'or')}
			>
				<option value="and">{t('routing.combine.and')}</option>
				<option value="or">{t('routing.combine.or')}</option>
			</select>
		</div>
	{/if}
	<div class="@container space-y-2">
		{#each group.conditions as condition, position (condition.id)}
			{#if condition.group}
				<div
					class="rounded-md border border-line bg-surface-2 p-2"
					role="group"
					aria-label={t('routing.group')}
					data-condition-group
				>
					<div class="flex items-start gap-1.5">
						<div class="min-w-0 flex-1">
							{@render conditions(condition.group, condition)}
						</div>
						<IconButton
							label={t('routing.removeGroup')}
							disabled={group.conditions.length === 1}
							onclick={() => removeCondition(group, holder, position)}
						>
							<IconX class="size-4" aria-hidden="true" />
						</IconButton>
					</div>
				</div>
			{:else}
				{@const error = valueError(condition)}
				{@const choices = choicesFor(condition)}
				{@const ordinal = ordinals.get(condition.id) ?? 0}
				<div data-condition={condition.kind}>
					<!-- One row where there is room for it; in less, as in a group, the values take a row of their own. -->
					<div
						class="grid grid-cols-[auto_minmax(0,1fr)_auto] items-start gap-1.5 @min-[22rem]:grid-cols-[auto_minmax(9rem,auto)_minmax(0,1fr)_auto]"
					>
						{@render negate(condition, t('routing.notOf', { number: ordinal }))}
						<select
							id="{conditionId(condition)}-kind"
							class="input"
							aria-label={t('routing.kind', { number: ordinal })}
							bind:value={condition.kind}
							onchange={() => changeKind(condition)}
							aria-invalid={error && choices ? true : undefined}
							aria-describedby={error && choices ? `${conditionId(condition)}-error` : undefined}
						>
							{#each kindsFor(group, condition) as kind (kind.name)}
								<option value={kind.name}>{kindLabel(kind.name)}</option>
							{/each}
						</select>
						{#if choices && choices.length > PICKER_FROM}
							<div
								class="order-4 col-span-3 min-w-0 @min-[22rem]:order-none @min-[22rem]:col-span-1"
							>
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
								class="order-4 col-span-3 flex min-h-8 min-w-0 flex-wrap items-center gap-1.5 @min-[22rem]:order-none @min-[22rem]:col-span-1"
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
									<a href={LISTS_ROUTE} class="text-xs text-link hover:underline">
										{t('routing.manageLists')}
									</a>
								{/if}
							</div>
						{:else}
							<input
								id="{conditionId(condition)}-value"
								class="input order-4 col-span-3 min-w-0 font-mono text-[13px] @min-[22rem]:order-none @min-[22rem]:col-span-1"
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
							disabled={group.conditions.length === 1}
							onclick={() => removeCondition(group, holder, position)}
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
			{/if}
		{/each}
	</div>
	<div class="mt-2 flex flex-wrap gap-1.5">
		<Button
			id={addId(holder)}
			variant="ghost"
			disabled={unusedKind(group, kinds) === null}
			onclick={() => addCondition(group)}
		>
			<IconPlus class="size-4" aria-hidden="true" />
			{t('routing.addCondition')}
		</Button>
		<Button
			id="{holder ? conditionId(holder) : routeId}-add-group"
			variant="ghost"
			onclick={() => addGroup(group)}
		>
			<IconPlus class="size-4" aria-hidden="true" />
			{t('routing.addGroup')}
		</Button>
	</div>
{/snippet}

<div data-route-conditions>
	<p class="field-label flex items-baseline gap-1">
		<span>{t('routing.when')}</span>
		<HelpTip
			concept={t('routing.when')}
			text={t('routing.valuesHint') + ' ' + t('routing.booleanHint') + ' ' + t('routing.sniffHint')}
		/>
	</p>
	{#if !route.conditions.length}
		<p class="mb-2 text-xs text-fg-muted" data-route-any>{t('routing.any')}</p>
	{/if}
	{@render conditions(route, null)}
</div>
