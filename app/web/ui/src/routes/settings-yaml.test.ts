import { expect, test } from 'vitest';
import { rawFixture } from '../../e2e/fixtures/api';
import { SAVED_PREFIX } from '../lib/api';
import { i18n } from '../lib/i18n.svelte';
import { en } from '../lib/i18n/en';
import { zh } from '../lib/i18n/zh';
import { toasts } from '../lib/toast.svelte';
import type { RawConfig } from '../lib/types';
import {
	alerts,
	badge,
	button,
	click,
	confirmDialog,
	field,
	notice,
	render,
	requested,
	settle,
	shortcut,
	type,
	unloadArmed,
	useSettingsHarness,
	writes,
	yamlForm
} from '../test/settingsHarness';

// Advanced YAML page.

let target: HTMLElement;
let raw: RawConfig;
let statusAddress: string;
let rawAfterSave: string | null;
let fail: Map<string, string>;
let down: Set<string>;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get raw() {
		return raw;
	},
	set raw(value) {
		raw = value;
	},
	get statusAddress() {
		return statusAddress;
	},
	set statusAddress(value) {
		statusAddress = value;
	},
	get rawAfterSave() {
		return rawAfterSave;
	},
	set rawAfterSave(value) {
		rawAfterSave = value;
	},
	get fail() {
		return fail;
	},
	set fail(value) {
		fail = value;
	},
	get down() {
		return down;
	},
	set down(value) {
		down = value;
	}
});

test('#/yaml shows the file verbatim; Ctrl+S PUTs the text, adopts the re-read and clears the badge', async () => {
	await render('#/yaml');
	expect(target.querySelector('h1')?.textContent).toBe('Config File');
	const source = field('yaml-source') as HTMLTextAreaElement;
	expect(source.value).toBe(rawFixture.yaml);
	expect(source.getAttribute('spellcheck')).toBe('false');
	expect(badge(yamlForm())).toBeNull();
	expect(unloadArmed()).toBe(false);

	const edited = rawFixture.yaml + '# trailing note\n';
	rawAfterSave = edited.replace('port:   18097', 'port: 18097');
	type('yaml-source', edited);
	expect(badge(yamlForm())).toBe('Unsaved changes');
	expect(unloadArmed()).toBe(true);
	source.focus();
	await shortcut();
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/raw', body: { yaml: edited } }]);
	expect(requested('GET /apis/configs/raw')).toBe(2);
	expect(source.value).toBe(rawAfterSave);
	expect(badge(yamlForm())).toBeNull();
	expect(toasts.list.map((toast) => toast.message)).toEqual(['Saved and applied.']);
	expect(requested('GET /apis/configs/status')).toBe(2);
	expect(alerts()).toEqual([]);
});

test('a file written with CRLF line breaks is not unsaved once an edit is undone', async () => {
	raw = { yaml: 'web_ui:\r\n  port: 18097\r\nrules: []\r\n' };
	await render('#/yaml');
	const source = field('yaml-source') as HTMLTextAreaElement;
	expect(source.value).toBe('web_ui:\n  port: 18097\nrules: []\n');
	type('yaml-source', source.value + '#');
	expect(badge(yamlForm())).toBe('Unsaved changes');
	type('yaml-source', source.value.slice(0, -1));
	expect(badge(yamlForm())).toBeNull();
	expect(unloadArmed()).toBe(false);
});

test('YAML reload asks only when dirty; cancel keeps the draft without a request; confirm restores the file', async () => {
	await render('#/yaml');
	click(button('Reload from disk'));
	await settle();
	expect(confirmDialog()).toBeNull();
	expect(requested('GET /apis/configs/raw')).toBe(2);
	expect(toasts.list.map((toast) => toast.message)).toEqual(['Reloaded from disk.']);

	type('yaml-source', 'rules: []\n');
	click(button('Reload from disk'));
	await settle();
	const question = confirmDialog()!;
	expect(question.textContent).toContain('Reload from disk and discard unsaved changes?');
	click(question.querySelectorAll('button')[0]);
	await settle();
	expect(requested('GET /apis/configs/raw')).toBe(2);
	expect(field('yaml-source').value).toBe('rules: []\n');
	expect(badge(yamlForm())).toBe('Unsaved changes');

	click(button('Reload from disk'));
	await settle();
	click(confirmDialog()!.querySelectorAll('button')[1]);
	await settle();
	expect(requested('GET /apis/configs/raw')).toBe(3);
	expect(field('yaml-source').value).toBe(rawFixture.yaml);
	expect(badge(yamlForm())).toBeNull();
	expect(toasts.list.map((toast) => toast.message)).toEqual([
		'Reloaded from disk.',
		'Reloaded from disk.'
	]);
	expect(writes()).toEqual([]);
});

test('YAML: a 400 keeps the text dirty; "saved, but" cleans it with a warning; a failed re-read keeps the saved text clean', async () => {
	await render('#/yaml');
	fail.set('PUT /apis/configs/raw', 'yaml: line 3: mapping values are not allowed in this context');
	type('yaml-source', 'web_ui: [\n');
	click(button('Save & Apply'));
	await settle();
	expect(requested('PUT /apis/configs/raw')).toBe(1);
	expect(badge(yamlForm())).toBe('Unsaved changes');
	expect(alerts()[0]).toContain('yaml: line 3: mapping values are not allowed in this context');
	expect(field('yaml-source').value).toBe('web_ui: [\n');
	expect(toasts.list).toEqual([]);

	fail.set('PUT /apis/configs/raw', SAVED_PREFIX + 'reload failed: bind: address already in use');
	fail.set('GET /apis/configs/raw', 'store is locked');
	type('yaml-source', 'rules: []\n');
	click(button('Save & Apply'));
	await settle();
	expect(requested('PUT /apis/configs/raw')).toBe(2);
	expect(requested('GET /apis/configs/raw')).toBe(2);
	expect(badge(yamlForm())).toBeNull();
	expect(field('yaml-source').value).toBe('rules: []\n');
	expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([
		['warning', 'saved, but reload failed: bind: address already in use']
	]);
	expect(alerts()[0]).toContain('store is locked');
	expect(raw.yaml).toBe('rules: []\n');
});

test('a YAML write without an answer stays dirty and is not reported as saved', async () => {
	await render('#/yaml');
	down.add('PUT /apis/configs/raw');
	type('yaml-source', 'rules: []\n');
	click(button('Save & Apply'));
	await settle();
	expect(toasts.list).toEqual([]);
	expect(badge(yamlForm())).toBe('Unsaved changes');
	expect(alerts()[0]).toContain(
		'The request did not complete. The change may or may not have been applied.'
	);
	expect(field('yaml-source').value).toBe('rules: []\n');
});

test('a YAML save failure follows a change of language: the banner is worded when shown', async () => {
	await render('#/yaml');
	down.add('PUT /apis/configs/raw');
	type('yaml-source', 'rules: []\n');
	click(button('Save & Apply'));
	await settle();
	expect(alerts()[0]).toContain(en.saveUncertain);
	try {
		i18n.setLanguage('zh');
		await settle();
		expect(alerts()[0]).toContain(zh.saveUncertain);
		expect(alerts()[0]).toContain(zh.recoveryHint);
	} finally {
		i18n.setLanguage('en');
	}
});

test('a YAML save that moves web_ui links to the address the status reports and skips the re-read', async () => {
	await render('#/yaml');
	type('yaml-source', 'web_ui:\n  port: 1099\n');
	statusAddress = '0.0.0.0:1099';
	click(button('Save & Apply'));
	await settle();
	expect(requested('PUT /apis/configs/raw')).toBe(1);
	expect(requested('GET /apis/configs/raw')).toBe(1);
	expect(badge(yamlForm())).toBeNull();
	expect(alerts()).toEqual(['The web UI has moved to 0.0.0.0:1099']);
	expect(notice()!.querySelector('a')?.getAttribute('href')).toBe(
		`http://${location.hostname}:1099/#/yaml`
	);
});
