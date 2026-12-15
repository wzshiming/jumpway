<script lang="ts">
	import IconChevronRight from '~icons/lucide/chevron-right';
	import { t } from '../../lib/i18n.svelte';
	import { HOME_ROUTE } from '../../lib/routes';

	// The way back to the overview, above the rule's title.
	interface Props {
		title: string;
	}

	let { title }: Props = $props();
</script>

<nav aria-label={t('breadcrumb')} class="mb-2 flex items-center gap-1 text-sm text-fg-muted">
	<a href={HOME_ROUTE} class="hover:text-fg">{t('page.overview')}</a>
	<IconChevronRight class="size-3.5" aria-hidden="true" />
	<span aria-current="page" class="truncate text-fg">{title}</span>
</nav>
