<script lang="ts">
	import type { Snippet } from 'svelte';
	import { busy } from '../../lib/busy.svelte';
	import BandTitle from '../../lib/components/ui/BandTitle.svelte';
	import Banner from '../../lib/components/ui/Banner.svelte';
	import FormActions from '../../lib/components/ui/FormActions.svelte';
	import { around, t } from '../../lib/i18n.svelte';
	import { settingsRoute, type FormSection } from '../../lib/routes';
	import { sectionHelp } from '../../lib/settingsSections.svelte';
	import type { IPDraft } from '../../lib/ipSettings';
	import type { WriteFailure } from '../../lib/write';

	// One settings section: a form of its own, shown while the address is the section's. The page
	// header names and explains it, so its legend is for screen readers; the explanation stays the
	// form's description.
	interface Props {
		section: FormSection;
		shown: boolean;
		title: string;
		// The form's description; the section's own explanation unless given.
		help?: string | null;
		// The one IP family the saved IP settings keep, which this section follows; '' keeps both.
		family?: IPDraft['family'];
		failure: WriteFailure | null;
		dirty: boolean;
		saving: boolean;
		onsave: () => void;
		// The form element, for focusing the field a save marks invalid.
		form?: HTMLFormElement | null;
		children: Snippet;
		// Below the save area, inside the form: what the draft would do.
		after?: Snippet;
		// Shows the title over the form, for a section that is part of a page of another, which the page header
		// does not name.
		titled?: boolean;
		// data-* attributes for the fieldset.
		[key: `data-${string}`]: unknown;
	}

	let {
		section,
		shown,
		title,
		help,
		family = '',
		failure,
		dirty,
		saving,
		onsave,
		form = $bindable(null),
		children,
		after,
		titled = false,
		...rest
	}: Props = $props();
	const heading = $derived(section + '-heading');
	// Derived, not a prop fallback, which would keep the language it was first read in.
	const description = $derived(help === undefined ? sectionHelp(section) : help);
</script>

<section aria-labelledby={heading} hidden={!shown} data-settings-panel={section}>
	{#if family}
		{@const [before, behind] = around('ipFamilyFollows', 'link', {
			family: family === 'ipv4' ? 'IPv4' : 'IPv6'
		})}
		<p class="mb-3 text-xs text-fg-muted" data-family-note={family}>
			{before}<a href={settingsRoute('ip')} class="text-link hover:underline"
				>{t('ipFamilyFollowsLink')}</a
			>{behind}
		</p>
	{/if}
	<form
		bind:this={form}
		novalidate
		autocomplete="off"
		aria-labelledby={heading}
		aria-describedby={description ? heading + '-help' : undefined}
		aria-busy={busy.value}
		onsubmit={(event) => {
			event.preventDefault();
			onsave();
		}}
	>
		<fieldset class="band pt-0" disabled={busy.value} {...rest}>
			<BandTitle hidden={!titled} id={heading} {title} help={description} />
			{#if failure}
				<Banner kind="error" title={failure.title} message={failure.message} />
			{/if}
			{@render children()}
			<FormActions {dirty} disabled={busy.value} {saving} />
			{@render after?.()}
		</fieldset>
	</form>
</section>
