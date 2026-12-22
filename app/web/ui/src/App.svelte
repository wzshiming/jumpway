<script lang="ts">
	import { onDestroy, untrack, type Component } from 'svelte';
	import IconMenu from '~icons/lucide/menu';
	import { hashLinks } from './lib/actions/links';
	import { ApiError } from './lib/api';
	import InspectHost from './lib/components/inspect/InspectHost.svelte';
	import Brand from './lib/components/shell/Brand.svelte';
	import MobileDrawer from './lib/components/shell/MobileDrawer.svelte';
	import MovedNotice from './lib/components/shell/MovedNotice.svelte';
	import Sidebar from './lib/components/shell/Sidebar.svelte';
	import Banner from './lib/components/ui/Banner.svelte';
	import Button from './lib/components/ui/Button.svelte';
	import ConfirmDialog from './lib/components/ui/ConfirmDialog.svelte';
	import IconButton from './lib/components/ui/IconButton.svelte';
	import StatusChip from './lib/components/ui/StatusChip.svelte';
	import ToastHost from './lib/components/ui/ToastHost.svelte';
	import TooltipHost from './lib/components/ui/TooltipHost.svelte';
	import { i18n, t } from './lib/i18n.svelte';
	import { language } from './lib/language.svelte';
	import { DESKTOP_QUERY, mediaQuery } from './lib/media.svelte';
	import { moved } from './lib/moved.svelte';
	import { pageTitle } from './lib/nav';
	import { router } from './lib/router.svelte';
	import { pageKey, type PageKind } from './lib/routes';
	import { SIDEBAR_ID, sidebar } from './lib/sidebar.svelte';
	import { runtimeState, status } from './lib/status.svelte';
	import { theme } from './lib/theme.svelte';
	import ConnectionsPage from './routes/ConnectionsPage.svelte';
	import BandwidthPage from './routes/BandwidthPage.svelte';
	import HostsPage from './routes/HostsPage.svelte';
	import LatencyPage from './routes/LatencyPage.svelte';
	import TargetsPage from './routes/TargetsPage.svelte';
	import ListsPage from './routes/ListsPage.svelte';
	import NodesPage from './routes/NodesPage.svelte';
	import OverviewPage from './routes/OverviewPage.svelte';
	import ProcessesPage from './routes/ProcessesPage.svelte';
	import ExitsPage from './routes/ExitsPage.svelte';
	import RuleEditorPage from './routes/RuleEditorPage.svelte';
	import SettingsPage from './routes/SettingsPage.svelte';
	import StatsRulesPage from './routes/StatsRulesPage.svelte';
	import YamlPage from './routes/YamlPage.svelte';

	const DRAWER_ID = 'navigation-drawer';

	// The page of every kind but the rule editor's, which takes the rule it edits: a kind added
	// without a page fails to compile instead of showing another page.
	const PAGES: Record<Exclude<PageKind, 'new' | 'rule'>, Component> = {
		overview: OverviewPage,
		nodes: NodesPage,
		lists: ListsPage,
		stats: StatsRulesPage,
		hosts: HostsPage,
		targets: TargetsPage,
		connections: ConnectionsPage,
		processes: ProcessesPage,
		latency: LatencyPage,
		bandwidth: BandwidthPage,
		exits: ExitsPage,
		settings: SettingsPage,
		yaml: YamlPage
	};

	// Language, route and sidebar width are resolved before the first render so nothing flashes.
	i18n.init();
	sidebar.init();
	const desktop = mediaQuery(DESKTOP_QUERY, true);
	const stops = [theme.init(), router.start(), status.subscribe(), desktop.start()];
	onDestroy(() => {
		for (const stop of stops.reverse()) stop();
		i18n.dispose();
	});

	const route = $derived(router.route);
	const title = $derived(pageTitle(route));
	const unreachable = $derived(status.error instanceof ApiError && status.error.unreachable);
	const runtime = $derived(runtimeState());
	const notice = $derived(moved.notice);
	const collapsed = $derived(sidebar.collapsed);

	let drawerOpen = $state(false);
	let menuButton = $state<HTMLButtonElement | null>(null);
	let main = $state<HTMLElement | null>(null);

	$effect(() => {
		document.title = title + ' \u00b7 ' + t('appName');
	});
	// The drawer only exists below the breakpoint; growing past it must not leave it flagged open.
	$effect(() => {
		if (desktop.matches) drawerOpen = false;
	});
	$effect(() => {
		const current = status.data;
		if (current) untrack(() => moved.reconcile(current, status.answered));
	});
	// The page shows the language of the tray, which either of them changes.
	$effect(() => {
		const current = status.data;
		if (current) untrack(() => language.adopt(current, status.answered));
	});
	// #main is the scroller, not the document: a new page starts at its top.
	$effect(() => {
		void route.kind;
		void route.name;
		void route.section;
		if (main) main.scrollTop = 0;
	});
</script>

<div
	class="relative flex h-dvh flex-col overflow-hidden md:grid md:grid-rows-1 {collapsed
		? 'md:grid-cols-[64px_minmax(0,1fr)]'
		: 'md:grid-cols-[224px_minmax(0,1fr)]'}"
	use:hashLinks
>
	<a
		href="#main"
		class="sr-only rounded-md bg-accent px-3 py-2 text-on-accent focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50"
		onclick={(event) => {
			event.preventDefault();
			main?.focus();
		}}
	>
		{t('skipToContent')}
	</a>
	{#if desktop.matches}
		<aside
			id={SIDEBAR_ID}
			class="flex min-h-0 flex-col overflow-y-auto border-r border-line bg-surface"
		>
			<div class={collapsed ? 'flex justify-center px-2 py-3' : 'flex items-center px-4 py-4'}>
				<Brand compact={collapsed} />
			</div>
			<Sidebar {collapsed} ontoggle={() => sidebar.toggle()} />
		</aside>
	{:else}
		<header class="flex h-12 shrink-0 items-center gap-2 border-b border-line bg-surface px-2">
			<IconButton
				label={t('openNavigation')}
				expanded={drawerOpen}
				controls={DRAWER_ID}
				bind:element={menuButton}
				onclick={() => (drawerOpen = true)}
			>
				<IconMenu class="size-5" aria-hidden="true" />
			</IconButton>
			<Brand />
			<span class="ml-auto">
				<StatusChip state={runtime} label={t(runtime === 'unknown' ? 'checking' : runtime)} />
			</span>
		</header>
		<MobileDrawer id={DRAWER_ID} bind:open={drawerOpen} opener={menuButton} />
	{/if}
	<main
		id="main"
		bind:this={main}
		tabindex="-1"
		class="relative min-h-0 min-w-0 flex-1 overflow-y-auto px-4 py-(--main-inset) outline-none [--main-inset:--spacing(5)] md:px-8 md:[--main-inset:--spacing(8)]"
	>
		<div class="mx-auto w-full max-w-[1200px]">
			{#if notice}
				<MovedNotice {notice} />
			{/if}
			{#if unreachable && (!notice || notice.kind === 'maybe')}
				<Banner kind="error" title={t('unreachable')} message={t('recoveryHint')}>
					<Button variant="secondary" onclick={() => void status.refresh()}>{t('retry')}</Button>
				</Banner>
			{/if}
			{#key pageKey(route)}
				<div class="motion-safe:animate-page-enter">
					{#if route.kind === 'new' || route.kind === 'rule'}
						<RuleEditorPage name={route.kind === 'rule' ? (route.name ?? '') : null} />
					{:else}
						{@const Page = PAGES[route.kind]}
						<Page />
					{/if}
				</div>
			{/key}
		</div>
	</main>
</div>
<TooltipHost />
<InspectHost />
<ToastHost />
<ConfirmDialog />
