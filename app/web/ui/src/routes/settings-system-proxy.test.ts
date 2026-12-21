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

// The items of Copy Proxy Command as the form shows them, name and command.
const commands = () =>
	Array.from(systemProxyForm().querySelectorAll('[data-copy-command]')).map((item) =>
		Array.from(item.querySelectorAll('input')).map((input) => input.value)
	);
const commandInputs = (index: number) =>
	Array.from(
		systemProxyForm().querySelectorAll('[data-copy-command]')[index].querySelectorAll('input')
	);
const edit = (input: HTMLInputElement, value: string) => {
	input.value = value;
	input.dispatchEvent(new Event('input', { bubbles: true }));
	flushSync();
};
const removeCommand = (index: number) =>
	click(systemProxyForm().querySelectorAll('[data-copy-command]')[index].querySelector('button'));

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
	// The six default commands, each an item of its own.
	expect(commands()).toEqual(
		DEFAULT_COPY_COMMANDS.map((command) => [command.name, command.command])
	);
	expect(resetButtons(systemProxyForm())).toHaveLength(0);

	toggle(protocol('socks'));
	toggle(field('system-proxy-bypass') as HTMLInputElement);
	// Edit the first, remove all the others but the second, and add one.
	edit(commandInputs(0)[0], 'curl');
	edit(commandInputs(0)[1], 'curl -x http://{address}');
	for (let left = DEFAULT_COPY_COMMANDS.length; left > 2; left--) removeCommand(2);
	expect(commands().map(([name]) => name)).toEqual(['curl', 'Shell git']);
	removeCommand(1);
	click(button('Add command', systemProxyForm()));
	await settle();
	expect(document.activeElement).toBe(commandInputs(1)[0]);
	edit(commandInputs(1)[0], ' wget ');
	edit(commandInputs(1)[1], '-e use_proxy=on');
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

test('the system proxy refuses no proxy at all, and items without a name or a command or with a name used before', async () => {
	await render('#/settings/system-proxy');
	toggle(protocol('http'));
	toggle(protocol('https'));
	edit(commandInputs(0)[0], '');
	edit(commandInputs(1)[1], ' ');
	click(button('Save & Apply', systemProxyForm()));
	await settle();
	expect(requested('PUT /apis/configs/system-proxy')).toBe(0);
	const text = systemProxyForm().textContent;
	expect(text).toContain('Choose at least one proxy.');
	expect(text).toContain('Enter a name.');
	expect(text).toContain('Enter a command.');
	expect(commandInputs(0)[0].getAttribute('aria-invalid')).toBe('true');
	// Editing a field clears its error.
	edit(commandInputs(1)[1], 'x');
	expect(commandInputs(1)[1].getAttribute('aria-invalid')).toBeNull();

	toggle(protocol('http'));
	edit(commandInputs(0)[0], 'Shell git');
	click(button('Save & Apply', systemProxyForm()));
	await settle();
	expect(requested('PUT /apis/configs/system-proxy')).toBe(0);
	expect(systemProxyForm().textContent).toContain('This name is already used.');
	expect(commandInputs(1)[0].getAttribute('aria-invalid')).toBe('true');
});

test('the system proxy reads what the config saved, and reset puts the defaults back', async () => {
	systemProxy = {
		protocols: ['socks'],
		copy_commands: [{ name: 'curl', command: 'curl -x {address}' }]
	};
	await render('#/settings/system-proxy');
	expect(protocol('http').checked).toBe(false);
	expect(protocol('socks').checked).toBe(true);
	expect(commands()).toEqual([['curl', 'curl -x {address}']]);
	expect(resetButtons(systemProxyForm())).toHaveLength(2);
	for (const reset of Array.from(systemProxyForm().querySelectorAll('[data-reset]'))) click(reset);
	expect(protocol('http').checked).toBe(true);
	expect(protocol('socks').checked).toBe(false);
	expect(commands()).toHaveLength(DEFAULT_COPY_COMMANDS.length);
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

test('removing every command leaves the defaults to the tray, and saves none', async () => {
	systemProxy = { copy_commands: [{ name: 'curl', command: 'curl -x {address}' }] };
	await render('#/settings/system-proxy');
	removeCommand(0);
	await settle();
	expect(commands()).toEqual([]);
	expect(systemProxyForm().textContent).toContain('No command: the tray offers the default ones.');
	expect(document.activeElement?.id).toBe('system-proxy-command-add');
	click(button('Save & Apply', systemProxyForm()));
	await settle();
	expect(writes().map((call) => call.body)).toEqual([{}]);
});
