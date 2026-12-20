import { expect, test } from 'vitest';
import { toasts } from '../lib/toast.svelte';
import {
	addressForm,
	alerts,
	badge,
	button,
	bypassForm,
	click,
	confirmDialog,
	field,
	render,
	requested,
	settle,
	shortcut,
	teardown,
	tunForm,
	type,
	udpForm,
	unloadArmed,
	useSettingsHarness,
	writes,
	yamlForm
} from '../test/settingsHarness';

// How every settings form behaves: drafts, sections, save controls and the navigation guard.

let target: HTMLElement;
let delay: Map<string, Promise<void>>;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get delay() {
		return delay;
	},
	set delay(value) {
		delay = value;
	}
});

test('#/settings loads both resources; each form tracks and saves its own draft', async () => {
	await render('#/settings');
	expect(target.querySelector('h1')?.textContent).toBe('Web UI');
	expect(field('web-ui-host').value).toBe('127.0.0.1');
	expect(field('web-ui-port').value).toBe('1088');
	expect(field('no-proxy-list').value).toBe('localhost\n127.0.0.1\n10.0.0.0/8');
	expect(field('no-proxy-env').value).toBe('NO_PROXY\nno_proxy');
	expect(field('no-proxy-files').value).toBe('');
	expect(badge(addressForm())).toBeNull();
	expect(badge(bypassForm())).toBeNull();
	expect(unloadArmed()).toBe(false);

	// The address stays where this page is served from, so saving it must not announce a move.
	type('web-ui-host', '');
	type('web-ui-port', location.port);
	expect(badge(addressForm())).toBe('Unsaved changes');
	expect(badge(bypassForm())).toBeNull();
	type('no-proxy-list', ' example.test \r\n\n10.0.0.0/8\nlocalhost\n');
	type('no-proxy-files', '\n  \n');
	expect(badge(bypassForm())).toBe('Unsaved changes');
	expect(unloadArmed()).toBe(true);

	click(button('Save & Apply', bypassForm()));
	await settle();
	expect(writes()).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/no-proxy',
			body: {
				list: ['example.test', '10.0.0.0/8', 'localhost'],
				from_env: ['NO_PROXY', 'no_proxy'],
				from_file: []
			}
		}
	]);
	expect(badge(bypassForm())).toBeNull();
	expect(badge(addressForm())).toBe('Unsaved changes');
	expect(field('web-ui-host').value).toBe('');
	expect(field('web-ui-port').value).toBe(location.port);
	// The DOM keeps the raw draft (CRLF normalised); only the request body is cleaned.
	expect(field('no-proxy-list').value).toBe(' example.test \n\n10.0.0.0/8\nlocalhost\n');
	expect(toasts.list.map((toast) => toast.message)).toEqual(['Saved and applied.']);
	expect(requested('GET /apis/configs/status')).toBe(2);

	// Ctrl+S saves the form that has the focus.
	field('web-ui-host').focus();
	await shortcut();
	expect(writes().map((call) => `${call.method} ${call.url}`)).toEqual([
		'PUT /apis/configs/no-proxy',
		'PUT /apis/configs/web-ui'
	]);
	expect(writes()[1].body).toEqual({ host: '', port: Number(location.port) });
	expect(badge(addressForm())).toBeNull();
	expect(alerts()).toEqual([]);
	expect(unloadArmed()).toBe(false);
	expect(requested('GET /apis/configs/web-ui')).toBe(1);
	expect(requested('GET /apis/configs/no-proxy')).toBe(1);

	// Nothing focused and nothing dirty: the shortcut writes nothing.
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	expect(writes()).toHaveLength(2);
});

test('each settings form is a section of its own: a sidebar entry with its own address, titled by its name; a section with unsaved edits is marked there', async () => {
	await render('#/settings');
	const entries = () =>
		Array.from(target.querySelectorAll<HTMLAnchorElement>('nav [data-nav-section]'));
	const entry = (key: string) =>
		target.querySelector<HTMLAnchorElement>(`nav [data-nav-section="${key}"]`)!;
	const panel = (key: string) =>
		target.querySelector<HTMLElement>(`[data-settings-panel="${key}"]`)!;
	const current = () =>
		entries()
			.filter((link) => link.getAttribute('aria-current') === 'page')
			.map((link) => link.dataset.navSection);
	const open = async (key: string) => {
		click(entry(key));
		await settle();
	};
	expect(entries().map((link) => link.textContent?.trim())).toEqual([
		'Web UI',
		'Language',
		'Launch at startup',
		'IP',
		'No proxy',
		'System proxy',
		'UDP',
		'DNS',
		'Fake IP',
		'Transparent proxy',
		'Compatibility',
		'IP location',
		'Defaults',
		'Authorization'
	]);
	// #/settings opens the first section; every section holds one form and stays mounted.
	expect(current()).toEqual(['web-ui']);
	expect(panel('web-ui').hidden).toBe(false);
	expect(panel('web-ui').querySelectorAll('form')).toHaveLength(1);
	expect(panel('web-ui').querySelector('#web-ui-host')).not.toBeNull();
	expect(panel('ip-location').hidden).toBe(true);
	expect(panel('ip-location').querySelector('[data-ip-location]')).not.toBeNull();
	expect(panel('ip').querySelector('#ip-family')).not.toBeNull();
	expect(panel('udp').contains(udpForm())).toBe(true);
	expect(panel('tun').contains(tunForm())).toBe(true);
	// A section is named by its form's heading, which the page header shows instead, with what it
	// is for behind the question mark.
	expect(panel('tun').getAttribute('aria-labelledby')).toBe('tun-heading');
	expect(panel('udp').querySelector('legend')?.className).toBe('sr-only');
	// The TUN and TPROXY forms are parts of the page of the transparent proxy, which name themselves.
	expect(panel('tun').querySelector('legend')?.className).not.toBe('sr-only');

	await open('no-proxy');
	expect(location.hash).toBe('#/settings/no-proxy');
	expect(current()).toEqual(['no-proxy']);
	expect(document.title).toBe('No proxy \u00b7 JumpWay');
	expect(target.querySelector('h1')?.textContent).toBe('No proxy');
	expect(target.querySelector('main h1 + [data-help]')?.getAttribute('aria-label')).toContain(
		'No proxy'
	);
	expect(panel('web-ui').hidden).toBe(true);
	expect(panel('no-proxy').hidden).toBe(false);

	// Moving between sections keeps the drafts and asks nothing; the sidebar marks the edited one.
	type('no-proxy-env', 'NO_PROXY');
	expect(entry('no-proxy').textContent).toContain('(Unsaved changes)');
	expect(entry('web-ui').textContent).not.toContain('Unsaved');
	await open('transparent-proxy');
	expect(current()).toEqual(['transparent-proxy']);
	expect(field('no-proxy-env').value).toBe('NO_PROXY');
	expect(entry('no-proxy').textContent).toContain('(Unsaved changes)');

	// An unfocused Ctrl+S that saves a form in another section shows that section first.
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	await settle();
	expect(current()).toEqual(['no-proxy']);
	expect(writes().map((call) => `${call.method} ${call.url}`)).toEqual([
		'PUT /apis/configs/no-proxy'
	]);
	expect(entry('no-proxy').textContent).not.toContain('Unsaved');
});

test('every save area is the same control: iconed Save & Apply submit, page actions as plain buttons; a write in flight spins without changing the caption', async () => {
	const actions = (root: ParentNode) => {
		const bar = root.querySelector<HTMLElement>('[data-form-actions]');
		if (!bar) throw new Error('missing form actions');
		const primary = bar.querySelector<HTMLButtonElement>('button[type="submit"]')!;
		return {
			sticky: bar.className.includes('sticky'),
			caption: primary.textContent?.trim(),
			icon: primary.querySelector('svg') !== null,
			disabled: primary.disabled,
			busy: primary.getAttribute('aria-busy'),
			spinner: primary.querySelector('[data-spinner]') !== null,
			others: Array.from(
				bar.querySelectorAll<HTMLButtonElement>('button:not([type="submit"])')
			).map((element) => [element.textContent?.trim(), element.type])
		};
	};
	const idle = {
		sticky: false,
		caption: 'Save & Apply',
		icon: true,
		disabled: false,
		busy: null,
		spinner: false,
		others: []
	};
	await render('#/settings');
	expect(actions(addressForm())).toEqual(idle);
	expect(actions(bypassForm())).toEqual(idle);

	// While one form writes, its button shows the spinner in place of the icon and the other
	// form is merely disabled.
	type('web-ui-host', '');
	type('web-ui-port', location.port);
	let release!: () => void;
	delay.set(
		'PUT /apis/configs/web-ui',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	click(button('Save & Apply', addressForm()));
	await settle();
	expect(actions(addressForm())).toEqual({
		...idle,
		disabled: true,
		busy: 'true',
		spinner: true
	});
	expect(actions(bypassForm())).toEqual({ ...idle, disabled: true });
	release();
	await settle();
	expect(actions(addressForm())).toEqual(idle);
	expect(actions(bypassForm())).toEqual(idle);

	teardown();
	await render('#/yaml');
	expect(actions(yamlForm())).toEqual({
		...idle,
		sticky: true,
		others: [['Reload from disk', 'button']]
	});
});

test('dirty settings ask before in-app navigation and keep the draft when cancelled', async () => {
	await render('#/settings');
	type('web-ui-host', '0.0.0.0');
	click(target.querySelector('nav a[href="#/yaml"]'));
	await settle();
	const question = confirmDialog()!;
	expect(question.textContent).toContain('Discard unsaved changes?');
	click(question.querySelectorAll('button')[0]);
	await settle();
	expect(location.hash).toBe('#/settings');
	expect(field('web-ui-host').value).toBe('0.0.0.0');
	expect(writes()).toEqual([]);
});
