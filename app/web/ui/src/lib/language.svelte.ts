import { i18n, isLanguage, type Language } from './i18n.svelte';
import { status } from './status.svelte';
import type { Status, StatusLanguage } from './types';

// What the Language settings offer: the language of the system JumpWay runs on, or one of its own.
export type LanguageChoice = 'system' | Language;

// The status loads asked before the last choice was saved: their answers predate it.
let asked = 0;

// The choice a saved language stands for; where JumpWay does not tell its language (an older
// one), the language this page shows, which is then its own.
export const storedChoice = (stored: StatusLanguage | null | undefined): LanguageChoice =>
	stored ? (isLanguage(stored.setting) ? stored.setting : 'system') : i18n.language;

// The language JumpWay keeps in its config, which the tray and every web UI page show: this page
// follows it, and the Language settings change it for all of them.
export const language = {
	// Shows the language of a status answer, the number answered, unless it was asked before the
	// last choice was saved.
	adopt(current: Status, answered: number) {
		if (answered <= asked) return;
		const shown = current.language?.current;
		if (isLanguage(shown)) i18n.adopt(shown);
	},
	// Shows a choice once saved: the system's language is system, unknown while null, and then
	// the next status brings it.
	saved(choice: LanguageChoice, system: Language | null) {
		asked = status.requested;
		if (choice !== 'system') {
			i18n.setLanguage(choice);
			return;
		}
		i18n.release();
		if (system) i18n.setLanguage(system);
	}
};
