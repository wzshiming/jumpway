import { expect, test } from 'vitest';
import { SAVED_PREFIX } from '../lib/api';
import { toasts } from '../lib/toast.svelte';
import type { NoProxy } from '../lib/types';
import {
	badge,
	button,
	bypassForm,
	click,
	field,
	render,
	requested,
	settle,
	type,
	useSettingsHarness
} from '../test/settingsHarness';

// No-proxy: failed and unanswered writes.

let noProxy: NoProxy;
let fail: Map<string, string>;
let down: Set<string>;

useSettingsHarness({
	get noProxy() {
		return noProxy;
	},
	set noProxy(value) {
		noProxy = value;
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

test('no-proxy: an ordinary 400 keeps the draft dirty; "saved, but" marks it clean with a warning', async () => {
	await render('#/settings');
	fail.set('PUT /apis/configs/no-proxy', 'no_proxy.list[0] "bad host" is not a host or CIDR');
	type('no-proxy-list', 'bad host');
	click(button('Save & Apply', bypassForm()));
	await settle();
	expect(requested('PUT /apis/configs/no-proxy')).toBe(1);
	expect(badge(bypassForm())).toBe('Unsaved changes');
	expect(bypassForm().querySelector('[role="alert"]')?.textContent).toContain(
		'"bad host" is not a host or CIDR'
	);
	expect(field('no-proxy-list').value).toBe('bad host');
	expect(toasts.list).toEqual([]);

	fail.set('PUT /apis/configs/no-proxy', SAVED_PREFIX + 'reload failed: dns lookup timed out');
	click(button('Save & Apply', bypassForm()));
	await settle();
	expect(requested('PUT /apis/configs/no-proxy')).toBe(2);
	expect(badge(bypassForm())).toBeNull();
	expect(bypassForm().querySelector('[role="alert"]')).toBeNull();
	expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([
		['warning', 'saved, but reload failed: dns lookup timed out']
	]);
	expect(noProxy.list).toEqual(['bad host']);
});

test('a no-proxy write without an answer keeps the draft and says so in the form', async () => {
	await render('#/settings');
	down.add('PUT /apis/configs/no-proxy');
	type('no-proxy-files', '/etc/no_proxy.txt');
	click(button('Save & Apply', bypassForm()));
	await settle();
	expect(toasts.list).toEqual([]);
	expect(badge(bypassForm())).toBe('Unsaved changes');
	expect(bypassForm().querySelector('[role="alert"]')?.textContent).toContain(
		'The request did not complete. The change may or may not have been applied.'
	);
	expect(field('no-proxy-files').value).toBe('/etc/no_proxy.txt');
});
