import { expect, test } from 'vitest';
import { privilegedFixture } from '../../e2e/fixtures/api';
import { SAVED_PREFIX } from '../lib/api';
import { i18n } from '../lib/i18n.svelte';
import { en } from '../lib/i18n/en';
import { zh } from '../lib/i18n/zh';
import { toasts } from '../lib/toast.svelte';
import type { PrivilegedStatus } from '../lib/types';
import {
	button,
	click,
	confirmDialog,
	field,
	render,
	settle,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// Authorization: the privileged service.

let target: HTMLElement;
let privileged: PrivilegedStatus;
let fail: Map<string, string>;
let delay: Map<string, Promise<void>>;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get privileged() {
		return privileged;
	},
	set privileged(value) {
		privileged = value;
	},
	get fail() {
		return fail;
	},
	set fail(value) {
		fail = value;
	},
	get delay() {
		return delay;
	},
	set delay(value) {
		delay = value;
	}
});

const authorizationForm = () =>
	target.querySelector<HTMLFormElement>('form[aria-labelledby="authorization-heading"]')!;
const serviceState = () =>
	authorizationForm().querySelector('[data-state]')?.textContent?.trim() ?? null;
const keepSwitch = () => field('privileged-keep') as HTMLInputElement;
const toggleKeep = () => click(keepSwitch());

test('Authorization: the privileged service shows whether it runs, and saving it off uninstalls it after asking', async () => {
	await render('#/settings/authorization');
	expect(target.querySelector('h1')?.textContent).toBe('Authorization');
	expect(serviceState()).toBe('Installed, runs when needed');
	expect(keepSwitch().checked).toBe(true);

	toggleKeep();
	click(button('Save & Apply', authorizationForm()));
	await settle();
	const question = confirmDialog()!;
	expect(question.textContent).toContain('Uninstall the privileged service?');
	// Named by its title, described by its message.
	const read = (attribute: string) =>
		document.getElementById(question.getAttribute(attribute)!)?.textContent?.trim();
	expect(read('aria-labelledby')).toBe(en.privilegedRemoveTitle);
	expect(read('aria-describedby')).toBe(en.privilegedRemoveMessage);
	// Cancelled: nothing is written, the draft stays.
	click(question.querySelectorAll('button')[0]);
	await settle();
	expect(writes()).toEqual([]);
	expect(keepSwitch().checked).toBe(false);

	click(button('Save & Apply', authorizationForm()));
	await settle();
	click(confirmDialog()!.querySelectorAll('button')[1]);
	await settle();
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/privileged', body: { keep: false } }]);
	expect(serviceState()).toBe('Not installed');
	expect(toasts.list.map((toast) => toast.message)).toEqual(['Privileged service uninstalled.']);

	// On again installs it, without asking.
	toggleKeep();
	click(button('Save & Apply', authorizationForm()));
	await settle();
	expect(confirmDialog()).toBeNull();
	expect(writes().at(-1)).toEqual({ method: 'PUT', url: '/apis/privileged', body: { keep: true } });
	expect(serviceState()).toBe('Installed, runs when needed');
});

test('Authorization: a setting saved whose service change failed is reported as a warning', async () => {
	fail.set('PUT /apis/privileged', SAVED_PREFIX + 'elevate: administrator privileges denied');
	await render('#/settings/authorization');
	toggleKeep();
	click(button('Save & Apply', authorizationForm()));
	await settle();
	click(confirmDialog()!.querySelectorAll('button')[1]);
	await settle();
	expect(toasts.list.map((toast) => toast.kind)).toEqual(['warning']);
	expect(serviceState()).toBe('Installed, runs when needed');
	expect(keepSwitch().checked).toBe(false);
});

test('Authorization: a status read that a later save overtakes does not replace its answer', async () => {
	await render('#/settings/authorization');
	fail.set('PUT /apis/privileged', SAVED_PREFIX + 'elevate: administrator privileges denied');
	let answerRead!: () => void;
	delay.set('GET /apis/privileged', new Promise<void>((resolve) => (answerRead = resolve)));
	// The service stops meanwhile: the read after the warning says so, but its answer is slow.
	privileged = { ...privileged, listening: false };
	toggleKeep();
	click(button('Save & Apply', authorizationForm()));
	await settle();
	click(confirmDialog()!.querySelectorAll('button')[1]);
	await settle();
	expect(toasts.list.map((toast) => toast.kind)).toEqual(['warning']);

	// Saved on again before that answer: the service is reinstalled and runs.
	fail.delete('PUT /apis/privileged');
	toggleKeep();
	click(button('Save & Apply', authorizationForm()));
	await settle();
	expect(serviceState()).toBe('Installed, runs when needed');
	answerRead();
	await settle();
	expect(serviceState()).toBe('Installed, runs when needed');
});

test('Authorization: a system without the privileged service says so, with nothing to save', async () => {
	privileged = { ...privilegedFixture, supported: false, installed: false, listening: false };
	await render('#/settings/authorization');
	expect(authorizationForm()).toBeNull();
	const panel = target.querySelector('[data-settings-panel="authorization"]')!;
	expect(panel.textContent).toContain('This system has no privileged service.');
});

test('Authorization: the form is described by the section explanation, in the language shown', async () => {
	await render('#/settings/authorization');
	const description = () =>
		target.querySelector(`#${authorizationForm().getAttribute('aria-describedby')}`)?.textContent;
	expect(description()).toBe(en.authorizationIntro);
	i18n.setLanguage('zh');
	await settle();
	expect(description()).toBe(zh.authorizationIntro);
});
