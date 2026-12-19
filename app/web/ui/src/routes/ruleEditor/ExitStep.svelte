<script lang="ts">
	import { busy } from '../../lib/busy.svelte';
	import WayEditor from '../../lib/components/rules/WayEditor.svelte';
	import BandTitle from '../../lib/components/ui/BandTitle.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { settingsRoute } from '../../lib/routes';
	import type { DraftErrors, HopDraft } from '../../lib/ruleEditor';
	import type { RouteDraft } from '../../lib/ruleRoutes';
	import type { Routing } from '../../lib/types';

	// The ways of the rule, from this machine on, edited on their map: the hops it opens the port
	// through, on a remote host, and the proxies connections pass on their way out; none connects
	// directly. The way out of a proxy rule is a tree: after its hops, and where any of them begins,
	// it can fork, and its routes send some connections on another way. The DNS, if any, resolves
	// the domains the connections go to before they leave, whatever way of the tree they take.
	interface Props {
		way: HopDraft[];
		routes: RouteDraft[];
		// The hops of the listen way; null where the rule listens on a virtual channel.
		listen: HopDraft[] | null;
		// The address clients connect to.
		address: string;
		// The target is a virtual channel: no hop leads there, and nothing is resolved.
		sealed: boolean;
		// The DNS the rule resolves by; '' for none.
		dns: string;
		errors: DraftErrors;
		// The names of the DNS to choose from; null while unknown.
		dnsChoices: readonly string[] | null;
		// A proxy rule forks its way; a forward has one target and one way to it.
		forks: boolean;
		// The target of a forward, shown where its way ends.
		target: string;
		// What routes can be made of, as the server has it; null while unknown.
		routing: Routing | null;
		// The names of the lists of the configuration.
		lists: readonly string[];
		// The names of the proxy rules the routes can hand connections to.
		rules: readonly string[];
		build: (current: string) => Promise<string | null>;
	}

	let {
		way = $bindable(),
		routes = $bindable(),
		listen = $bindable(),
		address,
		sealed,
		dns = $bindable(),
		errors = $bindable(),
		dnsChoices,
		forks,
		target,
		routing,
		lists,
		rules,
		build
	}: Props = $props();

	// A DNS the rule names that the config no longer has stays selectable, so it is not silently dropped.
	const choices = $derived.by(() => {
		const known = dnsChoices ?? [];
		return dns && !known.includes(dns) ? [dns, ...known] : known;
	});
</script>

<fieldset
	class="band"
	disabled={busy.value}
	aria-labelledby="exit-heading"
	aria-describedby="exit-heading-help"
>
	<BandTitle
		id="exit-heading"
		title={t('routeMap')}
		help={t(forks ? 'routing.mapHelp' : 'routing.mapHelpPlain')}
	/>
	<WayEditor
		bind:way
		bind:routes
		bind:listen
		bind:errors
		{address}
		{sealed}
		{forks}
		{target}
		{routing}
		{lists}
		{rules}
		{build}
	/>
	{#if !sealed}
		<div class="mt-4 max-w-sm">
			<Field id="exit-dns" label={t('ruleDNS')} help={t('ruleDNSHelp')}>
				{#snippet children({ describedBy })}
					<select id="exit-dns" class="input" bind:value={dns} aria-describedby={describedBy}>
						<option value="">{t('ruleDNSNone')}</option>
						{#each choices as name (name)}
							<option value={name}>{name}</option>
						{/each}
					</select>
				{/snippet}
			</Field>
			{#if dnsChoices !== null && dnsChoices.length === 0}
				<p class="mt-1 text-xs text-fg-muted" data-dns-empty>
					<a href={settingsRoute('dns')} class="text-link hover:underline">{t('ruleDNSAdd')}</a>
				</p>
			{/if}
		</div>
	{/if}
</fieldset>
