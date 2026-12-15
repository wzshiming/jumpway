<script lang="ts">
	import { tick, untrack } from 'svelte';
	import IconPlus from '~icons/lucide/plus';
	import IconTrash from '~icons/lucide/trash-2';
	import { configsApi } from '../../lib/api';
	import { busy } from '../../lib/busy.svelte';
	import Button from '../../lib/components/ui/Button.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import HelpTip from '../../lib/components/ui/HelpTip.svelte';
	import IconButton from '../../lib/components/ui/IconButton.svelte';
	import { t } from '../../lib/i18n.svelte';
	import {
		newOutbound,
		readRoute,
		routeDraftFrom,
		routeSnapshot,
		type OutboundDraft,
		type RouteDraft,
		type RouteErrors
	} from '../../lib/routeSettings';
	import type { WriteFailure } from '../../lib/settings';
	import type { Route, RouteQuery } from '../../lib/types';
	import RouteCheck from './RouteCheck.svelte';
	import { focusInvalid, writeSection } from './save';
	import SettingsForm from './SettingsForm.svelte';

	// Where the proxy rules send what they dial, by its destination: the routes in order, the sets
	// and outbounds they name, and whether domains are resolved for them. A destination can be
	// checked against the draft without saving it.
	interface Props {
		stored: Route;
		// The names of the proxy rules, which an outbound may go through and a check may decide by.
		proxyRules: string[];
		shown: boolean;
		dirty?: boolean;
	}

	let { stored, proxyRules, shown, dirty = $bindable(false) }: Props = $props();

	let route = $state<RouteDraft>(untrack(() => routeDraftFrom(stored)));
	let baseline = $state(untrack(() => routeSnapshot(route)));
	let errors = $state<RouteErrors>({});
	let saving = $state(false);
	let failure = $state<WriteFailure | null>(null);
	let form = $state<HTMLFormElement | null>(null);

	$effect.pre(() => {
		dirty = routeSnapshot(route) !== baseline;
	});

	const outboundErrors = (row: OutboundDraft) => errors.outbounds?.[row.id] ?? {};
	const clearOutbound = (row: OutboundDraft, field: 'name' | 'target') => {
		const own = errors.outbounds?.[row.id];
		if (own) delete own[field];
	};
	// The proxy rules an outbound may name, with the one it names even when that rule is gone.
	const ruleOptions = (row: OutboundDraft) =>
		row.rule && !proxyRules.includes(row.rule) ? [row.rule, ...proxyRules] : proxyRules;

	async function addOutbound() {
		const row = newOutbound('', proxyRules.length ? 'rule' : 'way', proxyRules[0] ?? '');
		route.outbounds.push(row);
		await tick();
		document.getElementById(`route-outbound-${row.id}-name`)?.focus();
	}

	async function removeOutbound(index: number) {
		route.outbounds.splice(index, 1);
		await tick();
		document.getElementById('route-add-outbound')?.focus();
	}

	// The draft as the server takes it, or null with its errors marked and the first focused.
	function read() {
		const result = readRoute(route);
		if (result.ok) return result.route;
		errors = result.errors;
		void focusInvalid('routing', form);
		return null;
	}

	function check(query: RouteQuery, signal: AbortSignal) {
		const body = read();
		return body && configsApi.decideRoute({ ...query, route: body }, signal);
	}

	async function save() {
		if (busy.value) return;
		const body = read();
		if (!body) return;
		await writeSection(
			() => configsApi.updateRoute(body),
			(value) => (saving = value),
			(value) => (failure = value),
			() => (baseline = routeSnapshot(route))
		);
	}
</script>

<SettingsForm
	section="routing"
	{shown}
	title={t('settingsSection.routing')}
	help={t('routingIntro')}
	{failure}
	{dirty}
	{saving}
	onsave={() => void save()}
	bind:form
>
	<div class="grid items-start gap-4 md:grid-cols-2">
		<Field id="route-rules" label={t('routeRules')} help={t('routeRulesHelp')}>
			{#snippet children({ describedBy })}
				<textarea
					id="route-rules"
					class="textarea font-mono text-[13px]"
					rows="9"
					bind:value={route.rules}
					placeholder={'direct->@office\ndirect->geo:CN\nwork->*.corp.example.com\nreject:udp->443'}
					aria-describedby={describedBy}
					spellcheck="false"></textarea>
			{/snippet}
		</Field>
		<Field
			id="route-sets"
			label={t('routeSets')}
			help={t('routeSetsHelp')}
			error={errors.routeSets ? t(errors.routeSets) : null}
		>
			{#snippet children({ describedBy, invalid })}
				<textarea
					id="route-sets"
					class="textarea font-mono text-[13px]"
					rows="9"
					bind:value={route.sets}
					placeholder="office = 10.8.0.0/16, 192.0.2.10"
					oninput={() => (errors.routeSets = undefined)}
					aria-invalid={invalid || undefined}
					aria-describedby={describedBy}
					spellcheck="false"></textarea>
			{/snippet}
		</Field>
	</div>

	<div class="mt-5" role="group" aria-labelledby="route-outbounds-heading">
		<div class="field-label flex items-baseline gap-1">
			<span id="route-outbounds-heading">{t('routeOutbounds')}</span>
			<HelpTip concept={t('routeOutbounds')} text={t('routeOutboundsHelp')} />
		</div>
		{#if route.outbounds.length}
			<ul class="grid gap-3">
				{#each route.outbounds as row, index (row.id)}
					{@const own = outboundErrors(row)}
					{@const prefix = `route-outbound-${row.id}`}
					<li
						class="grid items-start gap-3 rounded-md border border-line p-3 sm:grid-cols-[minmax(0,12rem)_minmax(0,10rem)_minmax(0,1fr)_auto]"
						data-outbound={row.name}
					>
						<Field
							id="{prefix}-name"
							label={t('outboundName')}
							error={own.name ? t(own.name) : null}
						>
							{#snippet children({ describedBy, invalid })}
								<input
									id="{prefix}-name"
									class="input font-mono text-[13px]"
									bind:value={row.name}
									oninput={() => clearOutbound(row, 'name')}
									aria-invalid={invalid || undefined}
									aria-describedby={describedBy}
									spellcheck="false"
								/>
							{/snippet}
						</Field>
						<Field id="{prefix}-kind" label={t('outboundKind')}>
							{#snippet children({ describedBy })}
								<select
									id="{prefix}-kind"
									class="input"
									bind:value={row.kind}
									onchange={() => clearOutbound(row, 'target')}
									aria-describedby={describedBy}
								>
									<option value="rule">{t('outboundKind.rule')}</option>
									<option value="way">{t('outboundKind.way')}</option>
								</select>
							{/snippet}
						</Field>
						{#if row.kind === 'rule'}
							<Field
								id="{prefix}-target"
								label={t('outboundRule')}
								help={t('outboundRuleHelp')}
								error={own.target ? t(own.target) : null}
							>
								{#snippet children({ describedBy, invalid })}
									<select
										id="{prefix}-target"
										class="input"
										bind:value={row.rule}
										onchange={() => clearOutbound(row, 'target')}
										aria-invalid={invalid || undefined}
										aria-describedby={describedBy}
									>
										<option value="" disabled>{t('outboundRuleChoose')}</option>
										{#each ruleOptions(row) as name (name)}
											<option value={name}>{name}</option>
										{/each}
									</select>
								{/snippet}
							</Field>
						{:else}
							<Field
								id="{prefix}-target"
								label={t('outboundWay')}
								help={t('outboundWayHelp')}
								error={own.target ? t(own.target) : null}
							>
								{#snippet children({ describedBy, invalid })}
									<textarea
										id="{prefix}-target"
										class="textarea font-mono text-[13px]"
										rows="2"
										bind:value={row.way}
										placeholder="socks5://office.example.com:1080"
										oninput={() => clearOutbound(row, 'target')}
										aria-invalid={invalid || undefined}
										aria-describedby={describedBy}
										spellcheck="false"></textarea>
								{/snippet}
							</Field>
						{/if}
						<div class="self-end pb-0.5">
							<IconButton
								label={t('removeOutbound', { name: row.name.trim() || index + 1 })}
								onclick={() => void removeOutbound(index)}
							>
								<IconTrash class="size-4" aria-hidden="true" />
							</IconButton>
						</div>
					</li>
				{/each}
			</ul>
		{:else}
			<p class="text-xs text-fg-muted" data-no-outbounds>{t('routeNoOutbounds')}</p>
		{/if}
		<div class="mt-2">
			<Button id="route-add-outbound" variant="secondary" onclick={() => void addOutbound()}>
				<IconPlus class="size-4" aria-hidden="true" />{t('addOutbound')}
			</Button>
		</div>
	</div>

	<div class="mt-4 flex items-center gap-1.5">
		<label class="inline-flex min-h-8 items-center gap-2 text-sm">
			<input
				id="route-resolve-domains"
				type="checkbox"
				role="switch"
				class="size-4 accent-accent"
				bind:checked={route.resolveDomains}
				aria-describedby="route-resolve-hint"
			/>
			{t('routeResolveDomains')}
		</label>
		<HelpTip concept={t('routeResolveDomains')} text={t('routeResolveDomainsHint')} />
		<p id="route-resolve-hint" class="sr-only">{t('routeResolveDomainsHint')}</p>
	</div>

	{#snippet after()}
		<RouteCheck {proxyRules} snapshot={routeSnapshot(route)} run={check} disabled={busy.value} />
	{/snippet}
</SettingsForm>
