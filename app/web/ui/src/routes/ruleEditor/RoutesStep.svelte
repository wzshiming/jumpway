<script lang="ts">
	import { busy } from '../../lib/busy.svelte';
	import BandTitle from '../../lib/components/ui/BandTitle.svelte';
	import { around, t } from '../../lib/i18n.svelte';
	import { settingsRoute } from '../../lib/routes';

	// A proxy rule's own routes, in place of the global ones of the Routing settings.
	interface Props {
		routes: string;
	}

	let { routes = $bindable() }: Props = $props();
	const [before, behind] = $derived(around('ruleRoutesHint', 'link'));
</script>

<fieldset
	class="band"
	disabled={busy.value}
	aria-labelledby="routes-heading"
	aria-describedby="routes-heading-help"
>
	<BandTitle id="routes-heading" title={t('ruleRoutes')} help={t('ruleRoutesHelp')} />
	<p id="rule-routes-hint" class="mb-2 text-xs text-fg-muted" data-routes-hint>
		{before}<a href={settingsRoute('routing')} class="text-link hover:underline"
			>{t('settingsSection.routing')}</a
		>{behind}
	</p>
	<label class="sr-only" for="rule-routes">{t('ruleRoutes')}</label>
	<textarea
		id="rule-routes"
		class="textarea font-mono text-[13px]"
		rows="4"
		bind:value={routes}
		placeholder={'direct->geo:cn\nproxy'}
		aria-describedby="rule-routes-hint"
		spellcheck="false"></textarea>
</fieldset>
