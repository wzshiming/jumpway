<script lang="ts">
	import { routeSummary } from '../../rule';
	import { routesDraftFrom } from '../../ruleRoutes';
	import type { Rule } from '../../types';
	import { hopsFrom } from '../../wayDraft';
	import VirtualPeers from './VirtualPeers.svelte';
	import WayMap from './WayMap.svelte';

	// The route of a rule on its overview card: the map its ways are edited on, with nothing to
	// pick or add. From this machine on, the hops it opens the port through, to where the clients
	// connect, and the exit chain with the routes that fork it, each to where it ends.
	interface Props {
		rule: Rule;
		// Every configured rule, for virtual peer links; null while unknown.
		rules: readonly Rule[] | null;
		// The listen address and target as the runtime reports them, else as configured.
		address: string;
		target: string;
	}

	let { rule, rules, address, target }: Props = $props();

	const route = $derived(routeSummary(rule));
	// The ways as the editor has them: the map draws what it edits.
	const listen = $derived(rule.listen.virtual ? null : hopsFrom(rule.listen.way));
	const sealed = $derived(route.exit === 'virtual');
	const hops = $derived(sealed ? [] : hopsFrom(rule.forward.way));
	const forks = $derived(route.exit === 'proxy');
	const routes = $derived(forks ? routesDraftFrom(rule.forward.routes) : []);
</script>

<div class="text-sm" data-route>
	<WayMap
		{hops}
		{routes}
		{listen}
		{forks}
		{sealed}
		{address}
		target={forks ? '' : target}
		readonly
	/>
	{#if rule.listen.virtual}
		<VirtualPeers side="listen" channel={rule.listen.virtual} {rules} self={rule.name} />
	{/if}
	{#if rule.forward.virtual}
		<VirtualPeers side="forward" channel={rule.forward.virtual} {rules} self={rule.name} />
	{/if}
</div>
