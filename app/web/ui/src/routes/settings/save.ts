import { tick } from 'svelte';
import { ApiError, errorMessage } from '../../lib/api';
import { busy } from '../../lib/busy.svelte';
import { t } from '../../lib/i18n.svelte';
import { router } from '../../lib/router.svelte';
import { settingsRoute, type SettingsSection } from '../../lib/routes';
import { writeFailure, type WriteFailure } from '../../lib/settings';
import { status } from '../../lib/status.svelte';
import { toasts } from '../../lib/toast.svelte';

// The section the settings page shows: its address's, the first one for a bare #/settings.
export const shownSection = (): SettingsSection => router.route.section || 'web-ui';

// Shows a section, before a save reports on its fields; moving between sections keeps every draft.
export function showSection(section: SettingsSection) {
	if (shownSection() !== section) void router.navigate(settingsRoute(section));
}

// Shows the section and focuses the first invalid control of its form once the errors just marked
// render.
export async function focusInvalid(section: SettingsSection, form: HTMLElement | null) {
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
	let applied = true;
	setSaving(true);
	try {
		await busy.run(put);
	} catch (reason) {
		setSaving(false);
		if (!(reason instanceof ApiError && reason.saved)) {
			setFailure(writeFailure(reason));
			return;
		}
		applied = false;
		toasts.warning(errorMessage(reason));
	}
	setSaving(false);
	rebaseline();
	if (applied) toasts.success(t('saved'));
	void status.refresh();
}
