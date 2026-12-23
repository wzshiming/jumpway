import { flushSync } from 'svelte';
import { expect, test } from 'vitest';
import type { CaptureAssign } from '../lib/types';
import {
	badge,
	button,
	click,
	render,
	settle,
	transparentForm,
	tunForm,
	tproxyForm,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// Transparent proxy: the matrix of the parts of the traffic and the entry that takes each, its
// definition as rules, and the TUN and TPROXY forms on the same page.

let target: HTMLElement;
let captureAssign: CaptureAssign | null;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get captureAssign() {
		return captureAssign;
	},
	set captureAssign(value) {
		captureAssign = value;
	}
});

const choice = (part: string, entry: string) =>
	target.querySelector<HTMLInputElement>(`[data-capture-choice="${part}:${entry}"]`)!;
const backstop = () => target.querySelector<HTMLInputElement>('[data-capture-backstop]');
const definition = (part: string, entry: string) =>
	target.querySelector(`[data-capture-definition="${part}:${entry}"]`)?.textContent?.trim();

test('the page holds the matrix with the TUN and TPROXY forms; a part changed shows its definition and saves', async () => {
	await render('#/settings/transparent-proxy');
	const panel = (name: string) =>
		target.querySelector<HTMLElement>(`[data-settings-panel="${name}"]`)!;
	for (const name of ['transparent-proxy', 'tun', 'tproxy']) expect(panel(name).hidden).toBe(false);
	expect(tunForm()).not.toBeNull();
	expect(tproxyForm()).not.toBeNull();
	expect(choice('tcp4', 'tun').checked).toBe(true);
	expect(definition('tcp4', 'tun')).toBe('tcp4 · captures');

	choice('tcp6', 'tproxy').click();
	flushSync();
	await settle();
	flushSync();
	expect(target.querySelector('[data-capture-custom]')).not.toBeNull();
	expect(definition('tcp6', 'tun')).toBe('pass:tcp6 · lets through');
	expect(definition('tcp6', 'tproxy')).toBe('tcp6 · captures');
	expect(badge(transparentForm())).toBe('Unsaved changes');
	click(button('Save & Apply', transparentForm()));
	await settle();
	expect(writes().filter((call) => call.method === 'PUT')).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/capture/share',
			body: { tcp4: 'tun', tcp6: 'tproxy', udp4: 'tun', udp6: 'tun', dns: '' }
		}
	]);
});

test('a preset fills the matrix in', async () => {
	await render('#/settings/tun');
	click(target.querySelector<HTMLButtonElement>('[data-capture-preset="auto"]')!);
	flushSync();
	expect(choice('tcp4', 'tun').checked).toBe(true);
	expect(choice('udp4', 'tun').checked).toBe(true);
	expect(choice('dns', '').checked).toBe(true);
	// Auto is the TUN with TPROXY behind it, for what bypasses the TUN.
	expect(backstop()!.checked).toBe(true);
	await settle();
	flushSync();
	expect(definition('tcp4', 'tun')).toBe('tcp4 · captures');
	expect(definition('tcp4', 'tproxy')).toBe('pass:tcp4 · lets through');
	click(button('Save & Apply', transparentForm()));
	await settle();
	expect(writes().filter((call) => call.method === 'PUT')).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/capture/share',
			body: { tcp4: 'tun', tcp6: 'tun', udp4: 'tun', udp6: 'tun', dns: '', backstop: true }
		}
	]);
});

test('the backstop is offered for a TUN that takes every part alone', async () => {
	await render('#/settings/transparent-proxy');
	expect(backstop()!.checked).toBe(false);
	backstop()!.click();
	flushSync();
	const pressed = (name: string) =>
		target.querySelector(`[data-capture-preset="${name}"]`)!.getAttribute('aria-pressed');
	expect(pressed('auto')).toBe('true');
	// A part given to TPROXY runs it already: the backstop goes, and is not saved.
	choice('udp6', 'tproxy').click();
	flushSync();
	expect(backstop()).toBeNull();
	click(button('Save & Apply', transparentForm()));
	await settle();
	expect(writes().find((call) => call.method === 'PUT')?.body).toEqual({
		tcp4: 'tun',
		tcp6: 'tun',
		udp4: 'tun',
		udp6: 'tproxy',
		dns: ''
	});
});

test('rules edited by hand are told so', async () => {
	captureAssign = null;
	await render('#/settings/transparent-proxy');
	expect(target.querySelector('[data-capture-hand-edited]')).not.toBeNull();
});
