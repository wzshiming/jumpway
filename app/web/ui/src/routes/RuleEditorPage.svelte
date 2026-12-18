<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { shortcut } from '../lib/actions/shortcut';
	import { errorMessage } from '../lib/api';
	import { busy } from '../lib/busy.svelte';
	import ChainFlow from '../lib/components/rules/ChainFlow.svelte';
	import UrlBuilderDialog from '../lib/components/rules/UrlBuilderDialog.svelte';
	import Banner from '../lib/components/ui/Banner.svelte';
	import Button from '../lib/components/ui/Button.svelte';
	import FormActions from '../lib/components/ui/FormActions.svelte';
	import HelpTip from '../lib/components/ui/HelpTip.svelte';
	import PageHeader from '../lib/components/ui/PageHeader.svelte';
	import { GEO_TYPING_DELAY_MS } from '../lib/geo.svelte';
	import { t } from '../lib/i18n.svelte';
	import { router } from '../lib/router.svelte';
	import { HOME_ROUTE } from '../lib/routes';
	import { RuleEditorPage } from '../lib/ruleEditorPage.svelte';
	import { guardUnsaved } from '../lib/unsavedGuard.svelte';
	import Breadcrumb from './ruleEditor/Breadcrumb.svelte';
	import EntryStep from './ruleEditor/EntryStep.svelte';
	import ExitStep from './ruleEditor/ExitStep.svelte';
	import GeneralStep from './ruleEditor/GeneralStep.svelte';
	import RuleEditorSkeleton from './ruleEditor/RuleEditorSkeleton.svelte';
	import TargetStep from './ruleEditor/TargetStep.svelte';

	// The editor reads in the order a connection travels: what the rule is (General), a preview of
	// its route, where connections come in (Entry), where a forward delivers (Forward target), the
	// proxies they pass on the way out (Exit chain), a tree where routes fork the way of a proxy
	// rule, drawn as one and edited a part at a time. Each step is a component bound to its part of one draft; RuleEditorPage loads,
	// checks and saves the draft as a whole.

	// null edits a new rule at #/new.
	interface Props {
		name: string | null;
	}

	let { name }: Props = $props();

	// App remounts this page per route name, and per #/new?rule=<name> copy source, so only the
	// initial values matter.
	// svelte-ignore state_referenced_locally
	const editor = new RuleEditorPage(name, name === null ? router.route.rule : '');
	let form = $state<HTMLFormElement | null>(null);
	let builder = $state<ReturnType<typeof UrlBuilderDialog>>();
	let building = false;

	onMount(() => editor.mount());

	guardUnsaved(() => editor.dirty);

	async function save() {
		if (building) return;
		if ((await editor.save()) !== 'invalid') return;
		await tick();
		const invalid = form?.querySelector<HTMLElement>('[aria-invalid="true"]');
		// A folded section opens to show the field it holds.
		const folded = invalid?.closest('details');
		if (folded) folded.open = true;
		invalid?.focus();
	}

	function remove() {
		if (!building) void editor.remove();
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

<Breadcrumb title={editor.title} />
<PageHeader title={editor.title} description={null} />

{#if editor.loadError}
	<Banner
		kind="error"
		title={editor.notFound
			? t('ruleNotFound', { name: editor.savedName ?? editor.source })
			: errorMessage(editor.loadError)}
		message={null}
	>
		{#if !editor.notFound}
			<Button variant="secondary" onclick={editor.load}>{t('retry')}</Button>
		{/if}
		<a href={HOME_ROUTE} class="btn btn-ghost">{t('page.overview')}</a>
	</Banner>
{:else if editor.ready}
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
		{#if editor.saveError}
			<Banner kind="error" title={editor.saveError.title} message={editor.saveError.message} />
		{/if}

		<GeneralStep bind:draft={editor.draft} bind:errors={editor.errors} />

		<section class="band" aria-labelledby="chain-heading">
			<h2 class="band-title flex items-center gap-1.5">
				<span id="chain-heading">{t('routePreview')}</span>
				<HelpTip concept={t('routePreview')} text={t('chainHint')} />
			</h2>
			<ChainFlow
				listenWay={editor.listenWay}
				forwardWay={editor.forwardWay}
				fork={editor.forkOutline}
				target={editor.targetLabel || (editor.forwarding ? '' : t('routeAnyTarget'))}
				address={editor.listenLabel}
				lookupDelay={GEO_TYPING_DELAY_MS}
			/>
		</section>

		<EntryStep
			bind:listen={editor.draft.listen}
			bind:errors={editor.errors}
			forwarding={editor.forwarding}
			rules={editor.peerRules}
			self={editor.self}
			channels={editor.listenChannels}
			build={openBuilder}
		/>

		{#if editor.forwarding}
			<TargetStep
				bind:target={editor.draft.target}
				bind:errors={editor.errors}
				rules={editor.peerRules}
				self={editor.self}
				channels={editor.targetChannels}
			/>
		{/if}

		{#if !editor.targetVirtual}
			<ExitStep
				bind:way={editor.draft.forward.way}
				bind:routes={editor.draft.forward.routes}
				bind:dns={editor.draft.forward.dns}
				bind:errors={editor.errors}
				dnsChoices={editor.dnsChoices}
				forks={!editor.forwarding}
				target={editor.targetLabel}
				routing={editor.routing}
				lists={editor.lists ?? []}
				build={openBuilder}
			/>
		{/if}

		<FormActions
			dirty={editor.dirty}
			disabled={busy.value || editor.loading}
			saving={editor.saving}
			sticky
		>
			{#snippet secondary()}
				<Button
					variant="secondary"
					disabled={busy.value || editor.loading}
					onclick={() => void router.navigate(HOME_ROUTE)}
				>
					{t('cancel')}
				</Button>
				{#if editor.savedName !== null}
					<Button
						variant="secondary"
						disabled={busy.value || editor.loading}
						onclick={editor.duplicate}
					>
						{t('duplicateRule')}
					</Button>
					<Button variant="danger" disabled={busy.value} onclick={remove}>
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
