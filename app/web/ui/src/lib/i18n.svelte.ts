import { en, type MessageKey } from './i18n/en';
import { zh } from './i18n/zh';
import { readStorage, writeStorage } from './storage';

export type Language = 'en' | 'zh';
export type { MessageKey };

export const LANGUAGES: readonly Language[] = ['en', 'zh'];
const LANGUAGE_STORAGE_KEY = 'jumpway.lang';

const messages: Record<Language, Record<MessageKey, string>> = { en, zh };

export const isLanguage = (value: unknown): value is Language =>
	LANGUAGES.includes(value as Language);

export function resolveLanguage(input: {
	query: string;
	stored: string | null;
	navigatorLanguages: readonly string[];
}): { language: Language; explicit: boolean } {
	const override = new URLSearchParams(input.query).get('lang');
	if (isLanguage(override)) return { language: override, explicit: true };
	if (isLanguage(input.stored)) return { language: input.stored, explicit: false };
	const zhPreferred = input.navigatorLanguages.some((value) => /^zh/i.test(value || ''));
	return { language: zhPreferred ? 'zh' : 'en', explicit: false };
}

let language = $state<Language>('en');
let explicit = $state(false);
let listening = false;

function apply(next: Language) {
	language = next;
	document.documentElement.lang = next === 'zh' ? 'zh-CN' : 'en';
}

// Back/Forward can land on an entry whose ?lang= differs from the current one.
function reconcile() {
	const resolved = resolveLanguage({
		query: location.search,
		stored: readStorage(LANGUAGE_STORAGE_KEY),
		navigatorLanguages: [navigator.language, ...(navigator.languages ?? [])]
	});
	explicit = resolved.explicit;
	apply(resolved.language);
}

export function t(key: MessageKey, values: Record<string, string | number> = {}): string {
	return messages[language][key].replace(/\{(\w+)\}/g, (_, name: string) =>
		String(values[name] ?? '')
	);
}

// The message of a key made from a name the server gave, as that of a kind of condition it has
// registered since this interface was written: fallback when there is none for it.
export function tOr(
	key: string,
	fallback: string,
	values: Record<string, string | number> = {}
): string {
	return Object.hasOwn(en, key) ? t(key as MessageKey, values) : fallback;
}

// A message cut around one placeholder, for text that wraps an element: [before, after].
export function around(
	key: MessageKey,
	name: string,
	values: Record<string, string | number> = {}
): [string, string] {
	const SLOT = '\u0000';
	const [before, after = ''] = t(key, { ...values, [name]: SLOT }).split(SLOT);
	return [before, after];
}

// The option that follows a default, named by the label of what the default does: "Default (every day)". The label
// goes inside the text, so its first letter is in lower case.
export const defaultOption = (label: string): string =>
	t('defaultOption', { choice: label.charAt(0).toLowerCase() + label.slice(1) });

export const i18n = {
	get language() {
		return language;
	},
	get explicit() {
		return explicit;
	},
	init() {
		if (!listening) {
			window.addEventListener('popstate', reconcile);
			listening = true;
		}
		reconcile();
	},
	setLanguage(next: Language) {
		apply(next);
		writeStorage(LANGUAGE_STORAGE_KEY, next);
		const params = new URLSearchParams(location.search);
		if (params.has('lang')) {
			params.set('lang', next);
			history.replaceState(history.state, '', location.pathname + '?' + params + location.hash);
			explicit = true;
		}
	},
	// Shows next, the language JumpWay shows in the tray, unless ?lang= pins this page's; it is kept
	// for the next load to start in.
	adopt(next: Language) {
		if (explicit) return;
		if (next !== language) apply(next);
		if (readStorage(LANGUAGE_STORAGE_KEY) !== next) writeStorage(LANGUAGE_STORAGE_KEY, next);
	},
	// Lets JumpWay's language apply again: ?lang= no longer pins this page's.
	release() {
		const params = new URLSearchParams(location.search);
		if (params.has('lang')) {
			params.delete('lang');
			const query = params.size ? '?' + params : '';
			history.replaceState(history.state, '', location.pathname + query + location.hash);
		}
		explicit = false;
	},
	dispose() {
		if (listening) {
			window.removeEventListener('popstate', reconcile);
			listening = false;
		}
		explicit = false;
		apply('en');
	}
};
