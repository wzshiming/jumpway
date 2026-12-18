import { flushSync } from 'svelte';
import { expect, test, vi } from 'vitest';
import type { StatusLanguage } from '../lib/types';
import {
	alerts,
	badge,
	button,
	click,
	languageForm,
	render,
	settings,
	settle,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// The language JumpWay keeps, which the tray and the web UI show alike: the tray's Language menu
// and these settings change it for both.

let target: HTMLElement;
let language: StatusLanguage | undefined;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get language() {
		return language;
	},
	set language(value) {
		language = value;
	}
});

const heading = () => target.querySelector('main h1')?.textContent?.trim();
const options = () =>
	Array.from(languageForm().querySelectorAll<HTMLInputElement>('input[type="radio"]')).map(
		(input) => input.value
	);
const checked = () =>
	languageForm().querySelector<HTMLInputElement>('input[type="radio"]:checked')?.value ?? null;
const choose = (value: string) => {
	click(languageForm().querySelector(`input[type="radio"][value="${value}"]`));
	flushSync();
};
async function save() {
	click(
		button(
			heading() === '\u8bed\u8a00' ? '\u4fdd\u5b58\u5e76\u5e94\u7528' : 'Save & Apply',
			languageForm()
		)
	);
	await settle();
	flushSync();
}

test('the page shows the language of the tray, and keeps it for the next load', async () => {
	language = { current: 'zh', setting: 'zh', system: 'en' };
	await render('#/');
	expect(heading()).toBe('\u89c4\u5219');
	expect(document.documentElement.lang).toBe('zh-CN');
	expect(localStorage.getItem('jumpway.lang')).toBe('zh');
});

test('the Language settings offer the system’s language, named, then each language; the saved one is checked', async () => {
	language = { current: 'zh', system: 'zh' };
	await render('#/settings/language');
	expect(heading()).toBe('\u8bed\u8a00');
	expect(options()).toEqual(['system', 'en', 'zh']);
	expect(checked()).toBe('system');
	expect(languageForm().querySelector('[data-language-option="system"]')?.textContent).toMatch(
		/\u8ddf\u968f\u7cfb\u7edf\s*\u7cfb\u7edf\u8bed\u8a00\u4e3a \u4e2d\u6587/
	);
	expect(target.querySelector('nav a[aria-current="page"]')?.getAttribute('href')).toBe(
		'#/settings/language'
	);
});

test('saving a language stores it in JumpWay for the tray, and the page shows it at once', async () => {
	language = { current: 'en', system: 'en' };
	await render('#/settings/language');
	expect(heading()).toBe('Language');
	expect(checked()).toBe('system');
	choose('zh');
	expect(badge(languageForm())).toBe('Unsaved changes');
	expect(heading()).toBe('Language');
	await save();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/language', body: { language: 'zh' } }
	]);
	expect(heading()).toBe('\u8bed\u8a00');
	expect(checked()).toBe('zh');
	expect(badge(languageForm())).toBeNull();

	choose('system');
	await save();
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/language',
		body: { language: '' }
	});
	expect(heading()).toBe('Language');
	expect(checked()).toBe('system');
	expect(badge(languageForm())).toBeNull();
});

test('a language chosen in the tray shows with the next status, in the page and in the form', async () => {
	language = { current: 'en', system: 'en' };
	await render('#/settings/language');
	expect(checked()).toBe('system');
	language = { current: 'zh', setting: 'zh', system: 'en' };
	await vi.advanceTimersByTimeAsync(5_000);
	flushSync();
	expect(heading()).toBe('\u8bed\u8a00');
	expect(checked()).toBe('zh');
	expect(badge(languageForm())).toBeNull();
});

test('?lang= pins the page, while the form still saves JumpWay’s language', async () => {
	language = { current: 'zh', setting: 'zh', system: 'en' };
	await render('?lang=en#/settings/language');
	expect(heading()).toBe('Language');
	expect(checked()).toBe('zh');
	choose('en');
	await save();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/language', body: { language: 'en' } }
	]);
	expect(location.search).toBe('?lang=en');
	// The system choice lets JumpWay's language apply again.
	choose('system');
	await save();
	expect(location.search).toBe('');
	expect(heading()).toBe('Language');
});

test('a language JumpWay could not save is told in the form, which keeps the choice', async () => {
	language = { current: 'en', system: 'en' };
	await render('#/settings/language');
	settings.fail.set('PUT /apis/configs/language', 'open config.yaml: permission denied');
	choose('zh');
	await save();
	expect(alerts()).toEqual([expect.stringContaining('open config.yaml: permission denied')]);
	expect(heading()).toBe('Language');
	expect(checked()).toBe('zh');
	expect(badge(languageForm())).toBe('Unsaved changes');
});

test('without the language from JumpWay the choice is the page’s own, with no system choice', async () => {
	await render('#/settings/language');
	expect(options()).toEqual(['en', 'zh']);
	expect(checked()).toBe('en');
	choose('zh');
	await save();
	expect(writes()).toEqual([]);
	expect(heading()).toBe('\u8bed\u8a00');
	expect(localStorage.getItem('jumpway.lang')).toBe('zh');
});
