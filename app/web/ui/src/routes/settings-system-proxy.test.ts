import { flushSync } from 'svelte';
import { expect, test } from 'vitest';
import { DEFAULT_COPY_COMMANDS } from '../lib/systemProxySettings';
import type { SystemProxy } from '../lib/types';
import {
	badge,
	button,
	click,
	field,
	render,
	requested,
	resetButtons,
	settle,
	systemProxyForm,
	type,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// System proxy: the proxies it sets, the bypass and the commands of Copy Proxy Command.

let systemProxy: SystemProxy;

useSettingsHarness({
	get systemProxy() {
		return systemProxy;
	},
	set systemProxy(value) {
		systemProxy = value;
	}
});

const protocol = (name: string) =>
	systemProxyForm().querySelector<HTMLInputElement>(`input[data-protocol="${name}"]`)!;

const toggle = (input: HTMLInputElement) => {
	input.checked = !input.checked;
	input.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
};

test('the system proxy shows its defaults and saves only what differs from them', async () => {
	await render('#/settings/system-proxy');
	expect(protocol('http').checked).toBe(true);
	expect(protocol('https').checked).toBe(true);
	expect(protocol('socks').checked).toBe(false);
	expect((field('system-proxy-bypass') as HTMLInputElement).checked).toBe(false);
	expect(field('system-proxy-commands').value.split('\n')[0]).toBe(
		'Shell = ' + DEFAULT_COPY_COMMANDS[0].command
	);
	expect(resetButtons(systemProxyForm())).toHaveLength(0);

	toggle(protocol('socks'));
	toggle(field('system-proxy-bypass') as HTMLInputElement);
	type('system-proxy-commands', 'curl = curl -x http://{address}\n\nwget =  -e use_proxy=on');
	expect(badge(systemProxyForm())).toBe('Unsaved changes');
	click(button('Save & Apply', systemProxyForm()));
	await settle();
	expect(writes().map((call) => [call.url, call.body])).toEqual([
		[
			'/apis/configs/system-proxy',
			{
				protocols: ['http', 'https', 'socks'],
				bypass: true,
				copy_commands: [
					{ name: 'curl', command: 'curl -x http://{address}' },
					{ name: 'wget', command: '-e use_proxy=on' }
				]
			}
		]
	]);
	expect(badge(systemProxyForm())).toBeNull();
});

test('the system proxy refuses no proxy at all and lines without a name or a command', async () => {
	await render('#/settings/system-proxy');
	toggle(protocol('http'));
	toggle(protocol('https'));
	type('system-proxy-commands', 'no equals sign');
	click(button('Save & Apply', systemProxyForm()));
	await settle();
	expect(requested('PUT /apis/configs/system-proxy')).toBe(0);
	const text = systemProxyForm().textContent;
	expect(text).toContain('Choose at least one proxy.');
	expect(text).toContain('Each line needs a name, an = and a command.');

	toggle(protocol('http'));
	type('system-proxy-commands', 'a = x\na = y');
	click(button('Save & Apply', systemProxyForm()));
	await settle();
	expect(requested('PUT /apis/configs/system-proxy')).toBe(0);
	expect(systemProxyForm().textContent).toContain('Each name can be used only once.');
});

test('the system proxy reads what the config saved, and reset puts the defaults back', async () => {
	systemProxy = {
		protocols: ['socks'],
		copy_commands: [{ name: 'curl', command: 'curl -x {address}' }]
	};
	await render('#/settings/system-proxy');
	expect(protocol('http').checked).toBe(false);
	expect(protocol('socks').checked).toBe(true);
	expect(field('system-proxy-commands').value).toBe('curl = curl -x {address}');
	expect(resetButtons(systemProxyForm())).toHaveLength(2);
	for (const reset of Array.from(systemProxyForm().querySelectorAll('[data-reset]'))) click(reset);
	expect(protocol('http').checked).toBe(true);
	expect(protocol('socks').checked).toBe(false);
	click(button('Save & Apply', systemProxyForm()));
	await settle();
	expect(writes().map((call) => call.body)).toEqual([{}]);
});

test('the system proxy saves the FTP proxy, the PAC, the automatic detection and turning off the rest', async () => {
	await render('#/settings/system-proxy');
	expect(protocol('ftp').checked).toBe(false);
	toggle(protocol('ftp'));
	toggle(field('system-proxy-auto-detect') as HTMLInputElement);
	toggle(field('system-proxy-exclusive') as HTMLInputElement);
	type('system-proxy-pac', 'http:///proxy.pac');
	click(button('Save & Apply', systemProxyForm()));
	await settle();
	expect(requested('PUT /apis/configs/system-proxy')).toBe(0);
	expect(systemProxyForm().textContent).toContain('Enter an absolute URL');

	type('system-proxy-pac', ' http://{address}/proxy.pac ');
	click(button('Save & Apply', systemProxyForm()));
	await settle();
	expect(writes().map((call) => call.body)).toEqual([
		{
			protocols: ['http', 'https', 'ftp'],
			pac: 'http://{address}/proxy.pac',
			auto_detect: true,
			exclusive: true
		}
	]);
	expect(systemProxy).toEqual(writes()[0].body);
});
