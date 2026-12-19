import { tick } from 'svelte';
import { t } from '../../lib/i18n.svelte';
import { router } from '../../lib/router.svelte';
import { settingsRoute, type FormSection, type SettingsSection } from '../../lib/routes';
import { status } from '../../lib/status.svelte';
import { toasts } from '../../lib/toast.svelte';
import { writeConfig, writeFailure, type WriteFailure } from '../../lib/write';

// The section the settings page shows: its address's, the first one for a bare #/settings.
export const shownSection = (): SettingsSection => router.route.section || 'web-ui';

// Shows a section, before a save reports on its fields; moving between sections keeps every draft.
// The nodes and the lists have a page of their own each, which is shown.
export function showSection(section: FormSection) {
	if (section !== 'lists' && section !== 'nodes' && shownSection() !== section)
		void router.navigate(settingsRoute(section));
}

// Shows the section and focuses the first invalid control of its form once the errors just marked
// render.
export async function focusInvalid(section: FormSection, form: HTMLElement | null) {
	showSection(section);
	await tick();
	form?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
}

// Saves one section with put. A refused write keeps the draft and reports why; once saved,
// applied or not, rebaseline marks the form clean.
export async function writeSection(
	put: () => Promise<unknown>,
	setSaving: (saving: boolean) => void,
	setFailure: (failure: WriteFailure | null) => void,
	rebaseline: () => void
) {
	setFailure(null);
	setSaving(true);
	const result = await writeConfig(put);
	setSaving(false);
	if (result.kind === 'failed') {
		setFailure(writeFailure(result.reason));
		return;
	}
	rebaseline();
	if (result.kind === 'applied') toasts.success(t('saved'));
	void status.refresh();
}
