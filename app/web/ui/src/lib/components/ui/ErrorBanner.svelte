<script lang="ts">
	import { errorMessage } from '../../api';
	import { t } from '../../i18n.svelte';
	import Banner from './Banner.svelte';
	import Button from './Button.svelte';

	// A failed load: the error's display text and a Retry button that runs the load again.
	interface Props {
		error: unknown;
		onretry: () => unknown;
	}

	let { error, onretry }: Props = $props();
</script>

<Banner kind="error" title={errorMessage(error)} message={null}>
	<Button variant="secondary" onclick={() => void onretry()}>{t('retry')}</Button>
</Banner>
