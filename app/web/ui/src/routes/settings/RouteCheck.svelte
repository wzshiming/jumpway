<script lang="ts">
	import { onDestroy } from 'svelte';
	import IconLoader from '~icons/lucide/loader-circle';
	import { errorMessage, isAborted } from '../../lib/api';
	import Button from '../../lib/components/ui/Button.svelte';
	import HelpTip from '../../lib/components/ui/HelpTip.svelte';
	import { redactCredentials } from '../../lib/format';
	import { t } from '../../lib/i18n.svelte';
	import { list, type RouteDecision, type RouteQuery } from '../../lib/types';

	// Where the routes of the draft send a destination, without dialing it or saving anything.
	interface Props {
		proxyRules: string[];
		// The draft as the form holds it; a result decided from another draft is marked stale.
		snapshot: string;
		// Decides the query by the draft, or returns null when the draft does not read, the form marking why.
		run: (query: RouteQuery, signal: AbortSignal) => Promise<RouteDecision> | null;
		disabled?: boolean;
	}

	let { proxyRules, snapshot, run, disabled = false }: Props = $props();

	let rule = $state('');
	let network = $state<'tcp' | 'udp'>('tcp');
	let address = $state('');
	let domain = $state('');
	let source = $state('');
	let addressError = $state(false);

	let result = $state<{ value: RouteDecision; snapshot: string; query: string } | null>(null);
	let failure = $state<string | null>(null);
	let pending = $state(false);
	let controller: AbortController | null = null;

	const query = (): RouteQuery => {
		const value: RouteQuery = { address: address.trim() };
		if (rule) value.rule = rule;
		if (network === 'udp') value.network = 'udp';
		if (domain.trim()) value.domain = domain.trim();
		if (source.trim()) value.source = source.trim();
		return value;
	};
	const current = $derived(JSON.stringify(query()));

	async function decide() {
		if (!address.trim()) {
			addressError = true;
			document.getElementById('route-check-address')?.focus();
			return;
		}
		controller?.abort();
		const own = new AbortController();
		const from = { snapshot, query: current };
		const promise = run(query(), own.signal);
		if (!promise) return;
		controller = own;
		pending = true;
		failure = null;
		try {
			result = { value: await promise, ...from };
		} catch (reason) {
			if (isAborted(reason)) return;
			result = null;
			failure = errorMessage(reason);
		} finally {
			if (controller === own) {
				controller = null;
				pending = false;
			}
		}
	}

	// Enter checks the destination; it must not submit, and so save, the form around it.
	function onkeydown(event: KeyboardEvent) {
		if (event.key !== 'Enter' || event.isComposing) return;
		event.preventDefault();
		if (!disabled && !pending) void decide();
	}

	onDestroy(() => controller?.abort());

	const outboundLabel = (outbound: string) =>
		outbound === 'proxy' || outbound === 'direct' || outbound === 'reject'
			? t(`routeOutbound.${outbound}`)
			: outbound;
</script>

<section
	class="mt-5 border-t border-line pt-4"
	aria-labelledby="route-check-heading"
	data-explain="route-check"
>
	<h3 class="mb-3 flex items-center gap-1.5 text-sm font-medium text-fg">
		<span id="route-check-heading">{t('routeCheck')}</span>
		<HelpTip concept={t('routeCheck')} text={t('routeCheckHelp')} />
	</h3>
	<div class="grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-[repeat(5,minmax(0,1fr))_auto]">
		<div class="min-w-0">
			<label class="field-label" for="route-check-rule">{t('routeCheckRule')}</label>
			<select id="route-check-rule" class="input" bind:value={rule}>
				<option value="">{t('routeCheckGlobal')}</option>
				{#each proxyRules as name (name)}
					<option value={name}>{name}</option>
				{/each}
			</select>
		</div>
		<div class="min-w-0">
			<label class="field-label" for="route-check-network">{t('routeCheckNetwork')}</label>
			<select id="route-check-network" class="input" bind:value={network}>
				<option value="tcp">TCP</option>
				<option value="udp">UDP</option>
			</select>
		</div>
		<div class="min-w-0">
			<label class="field-label" for="route-check-address">{t('routeCheckAddress')}</label>
			<input
				id="route-check-address"
				class="input font-mono text-[13px]"
				bind:value={address}
				placeholder="example.com:443"
				oninput={() => (addressError = false)}
				{onkeydown}
				aria-invalid={addressError || undefined}
				aria-describedby={addressError ? 'route-check-address-error' : undefined}
				spellcheck="false"
			/>
			{#if addressError}
				<p id="route-check-address-error" class="mt-1 text-xs text-danger">
					{t('routeCheckAddressRequired')}
				</p>
			{/if}
		</div>
		<div class="min-w-0">
			<label class="field-label" for="route-check-domain"
				>{t('routeCheckDomain')}
				<span class="font-normal text-fg-subtle">{t('optional')}</span></label
			>
			<input
				id="route-check-domain"
				class="input font-mono text-[13px]"
				bind:value={domain}
				placeholder="www.example.com"
				{onkeydown}
				spellcheck="false"
			/>
		</div>
		<div class="min-w-0">
			<label class="field-label" for="route-check-source"
				>{t('routeCheckSource')}
				<span class="font-normal text-fg-subtle">{t('optional')}</span></label
			>
			<input
				id="route-check-source"
				class="input font-mono text-[13px]"
				bind:value={source}
				placeholder="192.168.1.20:50000"
				{onkeydown}
				spellcheck="false"
			/>
		</div>
		<div class="self-end">
			<Button variant="secondary" disabled={disabled || pending} onclick={() => void decide()}>
				{#if pending}
					<IconLoader class="size-4 motion-safe:animate-spin" aria-hidden="true" />
				{/if}
				{t('routeCheckRun')}
			</Button>
		</div>
	</div>
	<div aria-live="polite">
		{#if failure}
			<p role="alert" class="mt-3 text-sm text-danger">{failure}</p>
		{:else if result}
			{@const decision = result.value}
			{#if result.snapshot !== snapshot || result.query !== current}
				<p role="status" class="mt-3 text-xs text-warning" data-explain-stale>
					{t('explainStale')}
				</p>
			{/if}
			<dl
				class="mt-3 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 rounded-md border border-line p-3 text-sm"
				data-route-decision={decision.outbound}
			>
				<dt class="text-fg-muted">{t('routeDecisionOutbound')}</dt>
				<dd class="font-medium" data-route-outbound>{outboundLabel(decision.outbound)}</dd>
				<dt class="text-fg-muted">{t('routeDecisionRoute')}</dt>
				<dd data-route-matched>
					{#if decision.index >= 0}
						<span class="text-fg-muted">#{decision.index + 1}</span>
						<code class="font-mono text-[13px]">{decision.route}</code>
					{:else}
						<span class="text-fg-muted">{t('routeDecisionNone')}</span>
					{/if}
				</dd>
				{#if list(decision.via).length}
					<dt class="text-fg-muted">{t('routeDecisionVia')}</dt>
					<dd class="font-mono text-[13px] break-all" data-route-via>
						{list(decision.via)
							.map((url) => redactCredentials(url))
							.join(' → ')}
					</dd>
				{/if}
				{#if decision.domain}
					<dt class="text-fg-muted">{t('routeDecisionDomain')}</dt>
					<dd class="font-mono text-[13px]">{decision.domain}</dd>
				{/if}
				{#if list(decision.addrs).length}
					<dt class="text-fg-muted">{t('routeDecisionAddrs')}</dt>
					<dd class="font-mono text-[13px] break-all" data-route-addrs>
						{#each list(decision.addrs) as addr, i (addr)}
							{#if i},
							{/if}<span class={addr === decision.addr ? 'font-semibold text-fg' : ''}>{addr}</span>
						{/each}
					</dd>
				{/if}
				{#if decision.country || decision.asn}
					<dt class="text-fg-muted">{t('routeDecisionLocation')}</dt>
					<dd data-route-location>
						{[decision.country, decision.asn ? 'AS' + decision.asn : '']
							.filter(Boolean)
							.join(' · ')}
					</dd>
				{/if}
				{#if decision.resolve_error}
					<dt class="text-fg-muted">{t('routeDecisionResolveError')}</dt>
					<dd class="text-warning" data-route-resolve-error>{decision.resolve_error}</dd>
				{/if}
			</dl>
		{/if}
	</div>
</section>
