<script lang="ts">
	import { tooltip } from '../../actions/tooltip.svelte';
	import { t } from '../../i18n.svelte';
	import { NAV_GROUPS, navCurrent, type NavItem } from '../../nav';
	import { router } from '../../router.svelte';
	import { settingsDirty } from '../../settingsSections.svelte';
	import RuntimeStatus from './RuntimeStatus.svelte';
	import SidebarFooter from './SidebarFooter.svelte';

	// collapsed: the icon rail; every link keeps its name through aria-label and a tooltip.
	// ontoggle: renders the collapse control in the footer; the drawer passes none.
	interface Props {
		collapsed?: boolean;
		ontoggle?: () => void;
	}

	let { collapsed = false, ontoggle }: Props = $props();

	const current = (item: NavItem) => navCurrent(item, router.route);
	// A settings section with unsaved edits carries a dot, in the rail too.
	const unsaved = (item: NavItem) => !!item.section && settingsDirty.has(item.section);
</script>

<RuntimeStatus compact={collapsed} />
<nav aria-label={t('navigation')} class="flex-1 px-2 py-2">
	{#each NAV_GROUPS as { group, items } (group)}
		{@const headingId = group ? 'nav-group-' + group : undefined}
		<div class={group ? 'mt-2.5' : ''}>
			{#if group}
				{#if collapsed}
					<hr class="mx-2 mb-2 border-line" />
				{:else}
					<h2 id={headingId} class="mb-0.5 px-2.5 text-xs leading-5 font-medium text-fg-muted">
						{t(group)}
					</h2>
				{/if}
			{/if}
			<ul class="space-y-0.5" aria-labelledby={collapsed ? undefined : headingId}>
				{#each items as item (item.hash)}
					<li>
						<a
							href={item.hash}
							aria-current={current(item) ? 'page' : undefined}
							aria-label={collapsed
								? t(item.label) + (unsaved(item) ? ` (${t('unsaved')})` : '')
								: undefined}
							class="relative flex items-center gap-2.5 rounded-md py-[2px] text-sm text-fg-muted transition-colors hover:bg-surface-2 hover:text-fg aria-[current=page]:bg-accent-soft aria-[current=page]:font-medium aria-[current=page]:text-accent {collapsed
								? 'justify-center px-0'
								: 'px-2.5'}"
							data-nav-section={item.section}
							use:tooltip={collapsed ? t(item.label) : null}
						>
							<item.icon class="size-4 shrink-0" aria-hidden="true" />
							{#if !collapsed}
								{t(item.label)}
							{/if}
							{#if unsaved(item)}
								<span
									class="size-1.5 shrink-0 rounded-full bg-warning {collapsed
										? 'absolute top-1 right-1.5'
										: ''}"
									aria-hidden="true"
									data-unsaved-dot
								></span>
								<span class="sr-only">({t('unsaved')})</span>
							{/if}
						</a>
					</li>
				{/each}
			</ul>
		</div>
	{/each}
</nav>
<SidebarFooter {collapsed} {ontoggle} />
