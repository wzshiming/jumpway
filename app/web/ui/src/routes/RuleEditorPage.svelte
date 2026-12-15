<script lang="ts">
	import { onMount, tick } from 'svelte';
	import IconChevronRight from '~icons/lucide/chevron-right';
	import { shortcut } from '../lib/actions/shortcut';
	import { ApiError, configsApi, errorMessage, isAborted } from '../lib/api';
	import { busy } from '../lib/busy.svelte';
	import ChainFlow from '../lib/components/rules/ChainFlow.svelte';
	import UrlBuilderDialog from '../lib/components/rules/UrlBuilderDialog.svelte';
	import Banner from '../lib/components/ui/Banner.svelte';
	import Button from '../lib/components/ui/Button.svelte';
	import FormActions from '../lib/components/ui/FormActions.svelte';
	import HelpTip from '../lib/components/ui/HelpTip.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import { confirm } from '../lib/confirm';
	import { GEO_TYPING_DELAY_MS } from '../lib/geo.svelte';
	import { t } from '../lib/i18n.svelte';
	import { router } from '../lib/router.svelte';
	import { duplicateRoute, HOME_ROUTE, ruleRoute } from '../lib/routes';
	import { chainSummary, hostPort, virtualAddress, virtualChannels } from '../lib/rule';
	import {
		draftFrom,
		duplicateName,
		emptyDraft,
		readRule,
		snapshot,
		wayOf,
		type DraftErrors,
		type RuleDraft
	} from '../lib/ruleEditor';
	import { status } from '../lib/status.svelte';
	import { toasts } from '../lib/toast.svelte';
	import { list, type Address, type Rule } from '../lib/types';
	import EntryStep from './ruleEditor/EntryStep.svelte';
	import ExitStep from './ruleEditor/ExitStep.svelte';
	import RoutesStep from './ruleEditor/RoutesStep.svelte';
	import GeneralStep from './ruleEditor/GeneralStep.svelte';
	import RuleEditorSkeleton from './ruleEditor/RuleEditorSkeleton.svelte';
	import TargetStep from './ruleEditor/TargetStep.svelte';

	// The editor reads in the order a connection travels: what the rule is (General), a preview of
	// its route, where connections come in (Entry), where a forward delivers (Forward target) and
	// the proxies they pass on the way out (Exit chain). Each step is a component bound to its part
	// of one draft; this page loads, checks and saves the draft as a whole.

	// null edits a new rule at #/new.
	interface Props {
		name: string | null;
	}

	let { name }: Props = $props();

	// The name the backend knows the rule by; set once a new rule is first saved so a retry is a PUT.
	// App remounts this page per route name, so only the initial prop matters.
	// svelte-ignore state_referenced_locally
	let savedName = $state<string | null>(name);
	// #/new?rule=<name> starts from a copy of that rule; App remounts the page when it changes.
	// svelte-ignore state_referenced_locally
	const source = name === null ? router.route.rule : '';
	// Bound by the form; `ready` gates it until the stored rule has been copied in.
	let draft = $state<RuleDraft>(emptyDraft());
	let ready = $state(false);
	let baseline = $state('');
	let loading = $state(false);
	let saving = $state(false);
	let loadError = $state.raw<unknown>(null);
	let saveError = $state<string | null>(null);
	let errors = $state<DraftErrors>({});
	let form = $state<HTMLFormElement | null>(null);
	let builder = $state<ReturnType<typeof UrlBuilderDialog>>();
	let building = false;
	let controller: AbortController | null = null;
	// All rules, for virtual peer links and channel suggestions; null while unknown.
	let peerRules = $state.raw<Rule[] | null>(null);
	let peerController: AbortController | null = null;
	// The configured web UI address the server checks listen addresses against; null while unknown.
	let webUI = $state.raw<Address | null>(null);
	let webUIController: AbortController | null = null;

	const dirty = $derived(ready && snapshot(draft) !== baseline);
	const forwarding = $derived(draft.mode === 'forward');
	const listenVirtual = $derived(draft.listen.kind === 'virtual');
	const targetVirtual = $derived(forwarding && draft.target.kind === 'virtual');
	const title = $derived(savedName ?? t('newRule'));
	const listenLabel = $derived(
		listenVirtual
			? virtualAddress(draft.listen.virtual.trim())
			: hostPort(draft.listen.host.trim(), draft.listen.port.trim() || '0')
	);
	const targetLabel = $derived(
		targetVirtual
			? virtualAddress(draft.target.virtual.trim())
			: forwarding && draft.target.port.trim()
				? hostPort(draft.target.host.trim(), draft.target.port.trim())
				: ''
	);
	const listenWay = $derived(listenVirtual ? [] : wayOf(draft.listen.way));
	const forwardWay = $derived(targetVirtual ? [] : wayOf(draft.forward.way));
	const self = $derived(savedName ?? '');
	const listenChannels = $derived(virtualChannels(peerRules ?? [], 'listen', self));
	const targetChannels = $derived(virtualChannels(peerRules ?? [], 'forward', self));
	const notFound = $derived(
		loadError instanceof ApiError && loadError.status === 400 && /not found/.test(loadError.message)
	);

	function adopt(next: RuleDraft) {
		draft = next;
		baseline = snapshot(next);
		ready = true;
	}

	// A copy is dirty from the start: leaving asks, and Save creates it under the suggested name.
	function adoptCopy(rule: Rule, taken: readonly Rule[] | null) {
		const next = draftFrom(rule);
		next.name = duplicateName(
			rule.name,
			(taken ?? []).map((entry) => entry.name)
		);
		draft = next;
		baseline = snapshot(emptyDraft());
		ready = true;
	}

	// Resolves to the rule list, or null once its failure has been reported.
	function loadPeers(): Promise<Rule[] | null> {
		peerController?.abort();
		const own = new AbortController();
		peerController = own;
		return configsApi.listRules(own.signal).then(
			(value) => {
				if (peerController !== own) return null;
				peerRules = list(value);
				return peerRules;
			},
			(reason: unknown) => {
				if (peerController === own && !isAborted(reason)) toasts.error(errorMessage(reason));
				return null;
			}
		);
	}

	// Only refines a check the server repeats, so a failed load stays quiet and skips it.
	function loadWebUI() {
		webUIController?.abort();
		const own = new AbortController();
		webUIController = own;
		configsApi.getWebUI(own.signal).then(
			(address) => {
				if (webUIController === own) webUI = address;
			},
			() => {
				if (webUIController === own) webUI = null;
			}
		);
	}

	function load() {
		controller?.abort();
		controller = null;
		loadError = null;
		saveError = null;
		errors = {};
		const peers = loadPeers();
		loadWebUI();
		const stored = savedName ?? (source || null);
		if (stored === null) {
			adopt(emptyDraft());
			return;
		}
		const own = new AbortController();
		controller = own;
		loading = true;
		configsApi
			.getRule(stored, own.signal)
			.then(
				async (rule) => {
					// A copy's name suggestion waits for the peer list, which never rejects.
					const taken = savedName === null ? await peers : null;
					if (controller !== own) return;
					if (savedName === null) adoptCopy(rule, taken);
					else adopt(draftFrom(rule));
				},
				(reason: unknown) => {
					if (controller === own && !isAborted(reason)) loadError = reason;
				}
			)
			.finally(() => {
				if (controller !== own) return;
				controller = null;
				loading = false;
			});
	}

	onMount(() => {
		load();
		const unregister = router.registerLeaveGuard(() => dirty);
		return () => {
			unregister();
			controller?.abort();
			controller = null;
			peerController?.abort();
			peerController = null;
			webUIController?.abort();
			webUIController = null;
		};
	});

	$effect(() => {
		if (!dirty) return;
		const warn = (event: BeforeUnloadEvent) => {
			event.preventDefault();
			event.returnValue = '';
		};
		window.addEventListener('beforeunload', warn);
		return () => window.removeEventListener('beforeunload', warn);
	});

	const markClean = () => {
		baseline = snapshot(draft);
	};

	async function save() {
		if (!ready || busy.value || loading || building) return;
		const result = readRule(draft, { others: peerRules ?? [], self: savedName, webUI });
		if (!result.ok) {
			errors = result.errors;
			await tick();
			const invalid = form?.querySelector<HTMLElement>('[aria-invalid="true"]');
			// A folded section opens to show the field it holds.
			const folded = invalid?.closest('details');
			if (folded) folded.open = true;
			invalid?.focus();
			return;
		}
		errors = {};
		saveError = null;
		const rule = result.rule;
		const previous = savedName;
		let applied = true;
		saving = true;
		try {
			await busy.run(() =>
				previous === null ? configsApi.createRule(rule) : configsApi.updateRule(previous, rule)
			);
		} catch (reason) {
			if (!(reason instanceof ApiError && reason.saved)) {
				saveError = errorMessage(reason);
				saving = false;
				return;
			}
			// On disk but not applied: the rule exists under its new name, so a retry must not POST again.
			applied = false;
			toasts.warning(errorMessage(reason));
		}
		saving = false;
		markClean();
		savedName = rule.name;
		if (peerRules) peerRules = [...peerRules.filter((entry) => entry.name !== previous), rule];
		if (applied) toasts.success(t('saved'));
		void status.refresh();
		const hash = ruleRoute(rule.name);
		if (router.route.hash !== hash) await router.navigate(hash, { replace: true });
	}

	async function remove() {
		const current = savedName;
		if (!ready || current === null || busy.value || building) return;
		const ok = await confirm({
			message: t('confirmDeleteRule', { name: current }),
			confirmLabel: t('deleteRule'),
			danger: true
		});
		if (!ok) return;
		saveError = null;
		let applied = true;
		try {
			await busy.run(() => configsApi.deleteRule(current));
		} catch (reason) {
			if (!(reason instanceof ApiError && reason.saved)) {
				saveError = errorMessage(reason);
				return;
			}
			applied = false;
			toasts.warning(errorMessage(reason));
		}
		markClean();
		if (applied) toasts.success(t('deleted'));
		void status.refresh();
		await router.navigate(HOME_ROUTE, { replace: true });
	}

	// Through the router so a dirty draft is asked about first.
	function duplicate() {
		if (savedName !== null) void router.navigate(duplicateRoute(savedName));
	}

	async function openBuilder(current: string): Promise<string | null> {
		if (building || busy.value || !builder) return null;
		building = true;
		try {
			return await builder.open(current);
		} finally {
			building = false;
		}
	}
</script>

<nav aria-label={t('breadcrumb')} class="mb-2 flex items-center gap-1 text-sm text-fg-muted">
	<a href={HOME_ROUTE} class="hover:text-fg">{t('page.overview')}</a>
	<IconChevronRight class="size-3.5" aria-hidden="true" />
	<span aria-current="page" class="truncate text-fg">{title}</span>
</nav>
<PageHeader {title} description={null} />

{#if loadError}
	<Banner
		kind="error"
		title={notFound ? t('ruleNotFound', { name: savedName ?? source }) : errorMessage(loadError)}
		message={null}
	>
		{#if !notFound}
			<Button variant="secondary" onclick={load}>{t('retry')}</Button>
		{/if}
		<a href={HOME_ROUTE} class="btn btn-ghost">{t('page.overview')}</a>
	</Banner>
{:else if ready}
	<form
		bind:this={form}
		novalidate
		autocomplete="off"
		aria-busy={busy.value}
		onsubmit={(event) => {
			event.preventDefault();
			void save();
		}}
		use:shortcut={{ key: 's', handler: () => form?.requestSubmit() }}
	>
		{#if saveError}
			<Banner kind="error" title={t('requestFailed')} message={saveError} />
		{/if}

		<GeneralStep bind:draft bind:errors />

		<section class="band" aria-labelledby="chain-heading">
			<h2 class="band-title flex items-center gap-1.5">
				<span id="chain-heading">{t('routePreview')}</span>
				<HelpTip concept={t('routePreview')} text={t('chainHint')} />
			</h2>
			<ChainFlow
				{listenWay}
				{forwardWay}
				target={targetLabel || (forwarding ? '' : t('routeAnyTarget'))}
				address={listenLabel}
				lookupDelay={GEO_TYPING_DELAY_MS}
			/>
		</section>

		<EntryStep
			bind:listen={draft.listen}
			bind:errors
			{forwarding}
			rules={peerRules}
			{self}
			channels={listenChannels}
			build={openBuilder}
		/>

		{#if forwarding}
			<TargetStep
				bind:target={draft.target}
				bind:errors
				rules={peerRules}
				{self}
				channels={targetChannels}
			/>
		{/if}

		{#if !targetVirtual}
			<ExitStep
				bind:way={draft.forward.way}
				bind:errors
				summary={chainSummary(forwardWay.length, targetLabel)}
				build={openBuilder}
			/>
		{/if}

		{#if !forwarding}
			<RoutesStep bind:routes={draft.forward.routes} />
		{/if}

		<FormActions {dirty} disabled={busy.value || loading} {saving} sticky>
			{#snippet secondary()}
				<Button
					variant="secondary"
					disabled={busy.value || loading}
					onclick={() => void router.navigate(HOME_ROUTE)}
				>
					{t('cancel')}
				</Button>
				{#if savedName !== null}
					<Button variant="secondary" disabled={busy.value || loading} onclick={duplicate}>
						{t('duplicateRule')}
					</Button>
					<Button variant="danger" disabled={busy.value} onclick={() => void remove()}>
						{t('deleteRule')}
					</Button>
				{/if}
			{/snippet}
		</FormActions>
	</form>
	<UrlBuilderDialog bind:this={builder} />
{:else}
	<RuleEditorSkeleton />
{/if}
