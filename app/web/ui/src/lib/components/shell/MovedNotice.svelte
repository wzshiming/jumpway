<script lang="ts">
	import { t, type MessageKey } from '../../i18n.svelte';
	import type { MovedNotice } from '../../moved.svelte';
	import Banner from '../ui/Banner.svelte';

	// The warning that follows a write which moved, or may have moved, the web UI listener.
	interface Props {
		notice: MovedNotice;
	}

	let { notice }: Props = $props();

	const TITLES: Record<MovedNotice['kind'], MessageKey> = {
		moved: 'movedTo',
		maybe: 'saveUncertain',
		unconfirmed: 'movedUnconfirmed',
		unknown: 'movedUnknown'
	};
	const MESSAGES: Partial<Record<MovedNotice['kind'], MessageKey>> = {
		maybe: 'movedMaybe',
		unconfirmed: 'recoveryHint'
	};

	const message = $derived(MESSAGES[notice.kind]);
</script>

<Banner kind="warning" title={t(TITLES[notice.kind])} message={message ? t(message) : null}>
	{#if notice.link}
		{#if notice.kind === 'unconfirmed'}
			<span class="text-fg-muted">{t('movedUnconfirmedAt')}</span>
		{/if}
		<a href={notice.link.href} class="btn btn-secondary font-mono">{notice.link.address}</a>
	{/if}
</Banner>
