import { configsApi, errorMessage } from './api';
import { busy } from './busy.svelte';
import { i18n, isLanguage, t, type Language } from './i18n.svelte';
import { status } from './status.svelte';
import { toasts } from './toast.svelte';
import type { Status } from './types';

// What the language switch offers: the language of the system JumpWay runs on, or one of its own.
export type LanguageChoice = 'system' | Language;

// The choice being saved, shown pressed meanwhile.
let choosing = $state<LanguageChoice | null>(null);
// The status loads asked before the last choice was saved: their answers predate it.
let asked = 0;

// The language JumpWay keeps in its config, which the tray and every web UI page show: this page
// follows it, and its switch changes it for all of them.
export const language = {
	// JumpWay tells its language: an older one does not, and the switch is then this page's alone.
	get shared(): boolean {
		return !!status.data?.language;
	},
	// The system's language, which the system choice stands for; null while unknown.
	get system(): Language | null {
		const system = status.data?.language?.system;
		return isLanguage(system) ? system : null;
	},
	// The choice the switch shows pressed: JumpWay's setting, but what this page shows where it is
	// its own (?lang= pins it, or JumpWay does not tell it).
	get choice(): LanguageChoice {
		if (choosing) return choosing;
		const shared = status.data?.language;
		if (!shared || i18n.explicit) return i18n.language;
		return isLanguage(shared.setting) ? shared.setting : 'system';
	},
	// Shows the language of a status answer, the number answered, unless a choice is being saved
	// or the answer was asked before the last was.
	adopt(current: Status, answered: number) {
		if (choosing || answered <= asked) return;
		const shown = current.language?.current;
		if (isLanguage(shown)) i18n.adopt(shown);
	},
	// Shows next on this page at once and saves it in JumpWay, for the tray and the other pages to
	// follow; a failure is told, and the next status brings JumpWay's language back.
	async choose(next: LanguageChoice) {
		if (choosing) return;
		if (next === 'system') {
			i18n.release();
			if (this.system) i18n.setLanguage(this.system);
		} else {
			i18n.setLanguage(next);
		}
		if (!this.shared) return;
		choosing = next;
		try {
			await busy.run(() => configsApi.selectLanguage(next === 'system' ? '' : next));
		} catch (reason) {
			toasts.error(t('languageSaveFailed', { error: errorMessage(reason) }));
		} finally {
			asked = status.requested;
			choosing = null;
		}
		await status.refresh();
	}
};
