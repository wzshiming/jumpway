<script lang="ts">
	import IconBan from '~icons/lucide/ban';
	import IconFlaskConical from '~icons/lucide/flask-conical';
	import { configsApi, errorMessage, isAborted } from '../../api';
	import { GEO_TYPING_DELAY_MS } from '../../geo.svelte';
	import { t, tOr } from '../../i18n.svelte';
	import { hopTitle, EXIT_ROLES } from '../../rule';
	import type { HopDraft } from '../../ruleEditor';
	import { HERE, readRoutes, ruleOf, WAY, type RouteDraft } from '../../ruleRoutes';
	import type { RouteTrace } from '../../types';
	import Address from '../inspect/Address.svelte';
	import HopRef from '../inspect/HopRef.svelte';
	import Button from '../ui/Button.svelte';

	// Tries a destination against the routes as they are edited, saved or not: the server matches
	// it by its lists and its databases, dialling nothing, and tells the route taken at each fork.
	// What that comes to is said here, where the connection leaves, and marked on the map.
	interface Props {
		// The hops of the rule before its fork, and the routes of the fork.
		way: readonly HopDraft[];
		routes: readonly RouteDraft[];
		// The routes the destination tried last takes, by RouteDraft.id; none once it no longer holds.
		traced: ReadonlySet<number>;
		// The protocols sniffing tells, which the destination can be tried as.
		protocols: readonly string[];
	}

	let { way, routes, traced = $bindable(), protocols }: Props = $props();

	let address = $state('');
	let network = $state('tcp');
	// As though sniffing told it; '' for none, which no route of a protocol matches.
	let protocol = $state('');

	// A protocol is carried over one network: choosing it chooses that.
	function chooseProtocol(chosen: string) {
		protocol = chosen;
		if (chosen === 'quic') network = 'udp';
		else if (chosen && chosen !== 'unknown') network = 'tcp';
	}
	function chooseNetwork(chosen: string) {
		network = chosen;
		if ((chosen === 'udp') !== (protocol === 'quic') && protocol && protocol !== 'unknown')
			protocol = '';
	}
	let busy = $state(false);
	let failure = $state('');
	// What the server answered, with the routes it was asked about: an edit of them since makes it
	// stale, and it is not shown.
	let answer = $state<{ trace: RouteTrace; asked: string } | null>(null);
	let running: AbortController | null = null;

	const asked = $derived(JSON.stringify(readRoutes(routes, {})));
	const trace = $derived(answer && answer.asked === asked ? answer.trace : null);

	const urlsOf = (hop: HopDraft) => hop.urls.map((url) => url.value.trim()).filter(Boolean);
	// The hop of a way the connections leave from: its exit node, the first that is filled in.
	const exitOf = (hops: readonly HopDraft[]) => hops.find((hop) => urlsOf(hop).length) ?? null;

	// What the path comes to: the routes taken, by their numbers, and how the connection ends.
	const outcome = $derived.by(() => {
		if (!trace) return null;
		const taken: { id: number; number: string; rest: boolean }[] = [];
		let exit = exitOf(way);
		let level = routes;
		let prefix = '';
		let end = HERE;
		for (const index of trace.path ?? []) {
			const route = level[index];
			if (!route) break;
			const number = prefix + (index + 1);
			taken.push({ id: route.id, number, rest: !route.conditions.length });
			if (route.target !== WAY) {
				end = route.target;
				break;
			}
			exit = exitOf(route.way) ?? exit;
			level = route.routes;
			prefix = number + '.';
		}
		return { taken, end, exit };
	});

	$effect(() => {
		traced = new Set(outcome?.taken.map((route) => route.id));
	});

	async function run(event: SubmitEvent) {
		event.preventDefault();
		const destination = address.trim();
		if (!destination) return;
		running?.abort();
		const controller = (running = new AbortController());
		busy = true;
		failure = '';
		const sent = asked;
		try {
			const result = await configsApi.traceRoute(
				{
					routes: JSON.parse(sent),
					address: destination,
					network,
					protocol: protocol || undefined
				},
				controller.signal
			);
			answer = { trace: result, asked: sent };
		} catch (error) {
			if (isAborted(error)) return;
			answer = null;
			failure = errorMessage(error);
		} finally {
			if (running === controller) {
				running = null;
				busy = false;
			}
		}
	}

	const actionOf = (target: string) => target.replace(/^action:/, '');
</script>

<form class="mt-4 rounded-lg border border-line bg-surface p-3" onsubmit={run} data-route-test>
	<p class="field-label flex items-center gap-1.5">
		<IconFlaskConical class="size-4 text-fg-muted" aria-hidden="true" />
		<label for="route-test-address">{t('routing.test')}</label>
	</p>
	<div class="flex flex-wrap items-start gap-1.5">
		<input
			id="route-test-address"
			class="input min-w-0 flex-1 basis-48 font-mono text-[13px]"
			type="text"
			bind:value={address}
			placeholder="example.com, 203.0.113.7:443"
			aria-describedby="route-test-hint"
			spellcheck="false"
			autocomplete="off"
			autocapitalize="none"
		/>
		<select
			class="input w-auto"
			aria-label={t('routing.testNetwork')}
			value={network}
			onchange={(event) => chooseNetwork(event.currentTarget.value)}
		>
			<option value="tcp">tcp</option>
			<option value="udp">udp</option>
		</select>
		<select
			class="input w-auto"
			aria-label={t('routing.testProtocol')}
			value={protocol}
			onchange={(event) => chooseProtocol(event.currentTarget.value)}
			data-route-test-protocol
		>
			<option value="">{t('routing.testNoProtocol')}</option>
			{#each protocols as value (value)}
				<option {value}>{value}</option>
			{/each}
		</select>
		<Button variant="secondary" type="submit" disabled={busy || !address.trim()}>
			{t('routing.testRun')}
		</Button>
	</div>
	<p id="route-test-hint" class="mt-1.5 text-xs text-fg-muted">{t('routing.testHint')}</p>
	{#if failure}
		<p class="mt-2 text-xs text-danger" role="alert" data-route-test-error>{failure}</p>
	{/if}
	{#if trace && outcome}
		<div class="mt-2 space-y-1 text-xs text-fg" aria-live="polite" data-route-test-result>
			<p class="flex flex-wrap items-center gap-x-1.5 gap-y-0.5">
				<Address
					address={`${trace.domain || trace.address || ''}`}
					class="text-[12px]"
					delay={GEO_TYPING_DELAY_MS}
				/>
				<span class="font-mono text-fg-muted">
					:{trace.port}
					{trace.network}{trace.protocol ? ' ' + trace.protocol : ''}
				</span>
				{#if trace.addresses?.length}
					<span class="text-fg-muted">{t('routing.testResolved')}</span>
					{#each trace.addresses as resolved (resolved)}
						<Address address={resolved} class="text-[12px]" />
					{/each}
				{/if}
			</p>
			<p data-route-test-path>
				{#if outcome.taken.length}
					<span class="text-fg-muted">{t('routing.testMatched')}</span>
					{#each outcome.taken as route, index (route.id)}
						{#if index}<span class="text-fg-subtle">{' \u2192 '}</span>{/if}
						<span class="font-medium">
							{route.rest ? t('routing.others') : t('routing.routeTitle', { number: route.number })}
						</span>
					{/each}
				{:else}
					<span class="text-fg-muted">{t('routing.testNone')}</span>
				{/if}
			</p>
			<p class="flex flex-wrap items-center gap-x-1.5 gap-y-0.5" data-route-test-end>
				{#if outcome.end === 'action:reject'}
					<span class="inline-flex items-center gap-1 text-danger">
						<IconBan class="size-3.5" aria-hidden="true" />
						{t('routing.testEnds.reject')}
					</span>
				{:else if outcome.end === 'action:direct'}
					{t('routing.testEnds.direct')}
				{:else if outcome.end.startsWith('action:')}
					{tOr('routing.short.' + actionOf(outcome.end), actionOf(outcome.end))}
				{:else if ruleOf(outcome.end) !== null}
					<!-- On along the routes of the rules it is handed to, one after another. -->
					{#each trace.rules?.length ? trace.rules : [{ rule: ruleOf(outcome.end) ?? '', path: [] }] as handoff, index (index)}
						<span data-route-test-rule={handoff.rule}>
							{t('routing.testEnds.rule', { rule: handoff.rule })}
							{handoff.path?.length
								? t('routing.testRuleRoute', { number: handoff.path.map((at) => at + 1).join('.') })
								: t('routing.testRuleNone')}
						</span>
					{/each}
				{:else if outcome.exit}
					<span class="text-fg-muted">{t('routing.testEnds.hop')}</span>
					<HopRef title={hopTitle(0, 1, EXIT_ROLES)} urls={urlsOf(outcome.exit)} />
				{:else}
					{t('routing.testEnds.local')}
				{/if}
			</p>
		</div>
	{/if}
</form>
