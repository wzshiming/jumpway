import { flushSync } from 'svelte';
import { expect, test, vi } from 'vitest';
import { toasts } from '../lib/toast.svelte';
import type { StatusStartup } from '../lib/types';
import {
	alerts,
	badge,
	button,
	click,
	field,
	render,
	settings,
	settle,
	startupForm,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// Whether JumpWay launches at startup, which the tray's Launch at Startup and these settings
// switch alike: the OS service that launches it is installed, or removed, at once.

let target: HTMLElement;
let startup: StatusStartup | undefined;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get startup() {
		return startup;
	},
	set startup(value) {
		startup = value;
	}
});

const heading = () => target.querySelector('main h1')?.textContent?.trim();
const panel = () => target.querySelector<HTMLElement>('[data-settings-panel="startup"]')!;
const enabled = () => (field('startup-enabled') as HTMLInputElement).checked;
const toggle = () => {
	click(field('startup-enabled'));
	flushSync();
};
async function save() {
	click(button('Save & Apply', startupForm()));
	await settle();
	flushSync();
}

test('the Launch at startup settings show whether the service that launches JumpWay is installed', async () => {
	startup = { supported: true, enabled: true };
	await render('#/settings/startup');
	expect(heading()).toBe('Launch at startup');
	expect(target.querySelector('nav a[aria-current="page"]')?.getAttribute('href')).toBe(
		'#/settings/startup'
	);
	expect(field('startup-enabled').getAttribute('role')).toBe('switch');
	expect(enabled()).toBe(true);
	expect(panel().querySelector('[data-startup]')?.getAttribute('data-startup')).toBe('enabled');
	expect(badge(startupForm())).toBeNull();
});

test('saving installs the service, then removes it, as the tray does', async () => {
	startup = { supported: true, enabled: false };
	await render('#/settings/startup');
	expect(enabled()).toBe(false);
	toggle();
	expect(badge(startupForm())).toBe('Unsaved changes');
	await save();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/startup', body: { enabled: true } }
	]);
	expect(toasts.list.map((toast) => toast.kind)).toEqual(['success']);
	expect(enabled()).toBe(true);
	expect(badge(startupForm())).toBeNull();

	toggle();
	await save();
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/startup',
		body: { enabled: false }
	});
	expect(startup).toEqual({ supported: true, enabled: false });
	expect(enabled()).toBe(false);
	expect(badge(startupForm())).toBeNull();
});

test('a change from the tray shows with the next status', async () => {
	startup = { supported: true, enabled: false };
	await render('#/settings/startup');
	expect(enabled()).toBe(false);
	startup = { supported: true, enabled: true };
	await vi.advanceTimersByTimeAsync(5_000);
	flushSync();
	expect(enabled()).toBe(true);
	expect(badge(startupForm())).toBeNull();
});

test('a service JumpWay could not install is told in the form, which keeps the choice', async () => {
	startup = { supported: true, enabled: false };
	await render('#/settings/startup');
	settings.fail.set(
		'PUT /apis/configs/startup',
		'open /etc/systemd/system/JumpWay.service: permission denied'
	);
	toggle();
	await save();
	expect(alerts()).toEqual([expect.stringContaining('permission denied')]);
	expect(enabled()).toBe(true);
	expect(badge(startupForm())).toBe('Unsaved changes');
	expect(startup).toEqual({ supported: true, enabled: false });
});

test.each([
	['without a service manager', { supported: false, enabled: false }],
	['from a JumpWay that does not tell', undefined]
])('%s there is nothing to switch', async (_, shared) => {
	startup = shared;
	await render('#/settings/startup');
	expect(panel().querySelector('form')).toBeNull();
	expect(panel().textContent).toContain(
		'This system has no service manager to launch JumpWay at startup with.'
	);
	expect(writes()).toEqual([]);
});
