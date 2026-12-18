import { flushSync, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import type { Address, Rule } from '../lib/types';
import {
	click,
	choose,
	save,
	settle,
	callLog,
	freshApi,
	mountApp,
	resetApp,
	rulesDom,
	stubFetch,
	type ApiState,
	type Call,
	type MountedApp
} from '../test/rulesHarness';

// The chain of hops and URLs, and the URL builder dialog that edits one hop. The exit chain is drawn
// left to right as connections pass it: the hop this machine dials first, hop 1, the exit node, last.

let target: HTMLElement;
let app: MountedApp | null = null;
let rules: Rule[];
let webUI: Address;
let calls: Call[];
let fail: ApiState['fail'];
let delay: ApiState['delay'];

const { writes } = callLog(() => calls);
const { type, button, badge, chain } = rulesDom(() => target);

function stubApi() {
	({ rules, webUI, calls, fail, delay } = freshApi());
	stubFetch(() => ({ rules, webUI, calls, fail, delay }));
}

async function render(hash: string) {
	({ target, app } = await mountApp(hash));
}

// The exit chain is a map of its hops, each picked on it to be edited beside it, one at a time.
const exit = () => target.querySelector<HTMLElement>('fieldset[aria-labelledby="exit-heading"]')!;
const map = () => exit().querySelector<HTMLElement>('[data-way-map]')!;
const panel = () => exit().querySelector<HTMLElement>('#exit-panel')!;
const read = (element: Element) => element.textContent!.replace(/\s+/g, ' ').trim();
const hops = () => Array.from(map().querySelectorAll<HTMLElement>('[data-hop]'));
const chips = () => hops().map(read);
const line = () => read(map().querySelector('[data-way-line]')!);
const title = () => read(panel().querySelector('h4')!);
const picked = () => read(map().querySelector('[aria-current="true"]')!);
async function pick(position: number) {
	click(hops()[position]);
	await settle();
}
// The URL of the exit node, hop 1: the last on the map.
async function exitNodeRow() {
	await pick(hops().length - 1);
	return panel().querySelector<HTMLInputElement>('input[id^="exit-url-"]')!;
}

beforeEach(() => {
	vi.useFakeTimers();
	stubApi();
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	resetApp();
});

test('hops and URLs can be added, reordered and removed while the map follows; keyed rows keep focus', async () => {
	await render('#/rules/db-tunnel');
	// Nothing on the way yet: the map is this machine and the target, and what is edited beside
	// it is what the way can begin with.
	expect(chips()).toEqual([]);
	expect(line()).toBe('This machine direct Target 127.0.0.1:5432');
	expect(panel().dataset.panel).toBe('none');

	click(button('Add hop', panel()));
	await settle();
	let urlInputs = panel().querySelectorAll<HTMLInputElement>('input[id^="exit-url-"]');
	expect(urlInputs).toHaveLength(1);
	expect(document.activeElement).toBe(urlInputs[0]);
	const first = urlInputs[0];
	type(first.id, 'ssh://ops@entry.example:22');
	// Typing never remounts the row: same element, focus untouched.
	expect(target.querySelector('#' + first.id)).toBe(first);
	expect(chips()).toEqual([
		'Hop 1 \u00b7 exit node \u00b7 dialed from this machine entry.example ssh'
	]);

	// A plus on the line adds there: after the hop there is, the new one is the exit node. A
	// forward has one target, so its way is not offered to fork: the plus adds the hop itself.
	expect(button('Add after hop 1', map())?.hasAttribute('aria-expanded')).toBe(false);
	click(button('Add after hop 1', map()));
	await settle();
	expect(map().querySelector('[data-gap-offers]')).toBeNull();
	urlInputs = panel().querySelectorAll<HTMLInputElement>('input[id^="exit-url-"]');
	expect(urlInputs).toHaveLength(1);
	expect(document.activeElement).toBe(urlInputs[0]);
	expect(title()).toBe('Hop 1 \u00b7 exit node');
	type(urlInputs[0].id, 'socks5://exit.example:1080');
	// One hop is edited at a time: the one picked on the map.
	await pick(0);
	expect(document.activeElement).toBe(panel());
	expect(title()).toBe('Hop 2 \u00b7 dialed from this machine');
	click(button('Add URL', panel()));
	await settle();
	urlInputs = panel().querySelectorAll<HTMLInputElement>('input[id^="exit-url-"]');
	expect(urlInputs).toHaveLength(2);
	expect(document.activeElement).toBe(urlInputs[1]);
	type(urlInputs[1].id, 'ssh://ops@entry-2.example:22');

	expect(chips()).toEqual([
		'Hop 2 \u00b7 dialed from this machine entry.example ssh +1',
		'Hop 1 \u00b7 exit node exit.example socks5'
	]);
	expect(picked()).toBe('Hop 2 \u00b7 dialed from this machine entry.example ssh +1');
	expect(line()).toBe(
		'This machine Hop 2 \u00b7 dialed from this machine entry.example ssh +1 Hop 1 \u00b7 exit node exit.example socks5 Target 127.0.0.1:5432'
	);
	expect(chain().slice(1)).toEqual([
		'Hop 1 \u00b7 binds the port \u00b7 dialed from this machine ssh://edge.example:22',
		'This machine',
		'Hop 2 \u00b7 entry node \u00b7 dialed from this machine ssh://entry.example:22 ssh://entry-2.example:22',
		'Hop 1 \u00b7 exit node socks5://exit.example:1080',
		'Target 127.0.0.1:5432'
	]);

	// The exit node moves before the other: it is the one this machine dials then.
	await pick(1);
	expect(button('Move later', panel())?.disabled).toBe(true);
	click(button('Move earlier', panel()));
	await settle();
	expect(chips()).toEqual([
		'Hop 2 \u00b7 dialed from this machine exit.example socks5',
		'Hop 1 \u00b7 exit node entry.example ssh +1'
	]);
	expect(title()).toBe('Hop 2 \u00b7 dialed from this machine');
	expect(document.activeElement?.getAttribute('aria-label')).toBe('Move later');

	await pick(1);
	click(button('Remove', panel()));
	await settle();
	expect(panel().querySelectorAll('input[id^="exit-url-"]')).toHaveLength(1);
	// Without the hop that was edited, the one left is.
	await pick(0);
	click(button('Delete hop', panel()));
	await settle();
	expect(chips()).toEqual([
		'Hop 1 \u00b7 exit node \u00b7 dialed from this machine entry-2.example ssh'
	]);
	expect(title()).toBe('Hop 1 \u00b7 exit node \u00b7 dialed from this machine');
	expect(document.activeElement).toBe(panel());

	await save();
	expect((writes()[0].body as Rule).forward.way).toEqual([
		{ lb: ['ssh://ops@entry-2.example:22'] }
	]);
});

test('the URL builder prefills from the row, previews live, and Cancel or Escape change nothing', async () => {
	await render('#/rules/office');
	const row = await exitNodeRow();
	expect(row.value).toBe('socks5://demo:placeholder@hop-a.example:1080');
	const wand = button('Build\u2026', row.parentElement!)!;
	wand.focus();
	click(wand);
	await settle();
	const dialog = target.querySelector<HTMLDialogElement>(
		'dialog[open][aria-labelledby="url-builder-title"]'
	)!;
	expect(dialog).not.toBeNull();
	const value = (id: string) =>
		dialog.querySelector<HTMLInputElement | HTMLSelectElement>('#' + id)!.value;
	expect(value('url-builder-protocol')).toBe('socks5');
	expect(value('url-builder-username')).toBe('demo');
	expect(value('url-builder-password')).toBe('placeholder');
	expect(dialog.querySelector<HTMLInputElement>('#url-builder-password')?.type).toBe('password');
	expect(value('url-builder-host')).toBe('hop-a.example');
	expect(value('url-builder-port')).toBe('1080');
	expect(document.activeElement).toBe(dialog.querySelector('#url-builder-username'));
	const preview = () => dialog.querySelector('output')!.textContent!.trim();
	expect(preview()).toBe('socks5://demo:placeholder@hop-a.example:1080');

	type('url-builder-host', '');
	expect(preview()).toBe('socks5://demo:placeholder@:1080');
	expect(button('Use URL', dialog)?.disabled).toBe(true);
	expect(dialog.querySelector('[role="status"]')?.textContent?.trim()).toBe(
		'Host and a numeric port are required.'
	);
	type('url-builder-host', 'fd00::5');
	type('url-builder-password', 'p@ss');
	expect(preview()).toBe('socks5://demo:p%40ss@[fd00::5]:1080');
	expect(button('Use URL', dialog)?.disabled).toBe(false);

	click(button('Cancel', dialog));
	await settle();
	expect(dialog.open).toBe(false);
	expect(row.value).toBe('socks5://demo:placeholder@hop-a.example:1080');
	expect(badge()).toBeNull();
	expect(document.activeElement).toBe(wand);

	click(wand);
	await settle();
	expect(dialog.open).toBe(true);
	// Escape: the browser removes `open`, then fires close.
	dialog.open = false;
	dialog.dispatchEvent(new Event('close'));
	await settle();
	expect(row.value).toBe('socks5://demo:placeholder@hop-a.example:1080');
	expect(badge()).toBeNull();

	click(wand);
	await settle();
	const select = dialog.querySelector<HTMLSelectElement>('#url-builder-protocol')!;
	// Each protocol reads as its URL scheme, the command clients grouped after the proxies.
	expect(
		[...select.querySelectorAll('optgroup')].map((group) => [
			group.label,
			[...group.querySelectorAll('option')].map((option) => option.textContent)
		])
	).toEqual([
		['Proxies', ['http', 'socks4', 'socks4a', 'socks5', 'socks5h', 'ssh', 'ss (shadowsocks)']],
		['Commands (cmd:, nc:, exec:)', ['cmd: (command)', 'nc: (netcat)', 'exec:']]
	]);
	select.value = 'shadowsocks';
	select.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	expect(value('url-builder-encrypto')).toBe('aes-256-gcm');
	expect(value('url-builder-port')).toBe('8379');
	expect(button('Use URL', dialog)?.disabled).toBe(true);
	type('url-builder-host', 'ss.example');
	type('url-builder-password', 'secret');
	expect(preview()).toBe('ss://aes-256-gcm:secret@ss.example:8379');
	dialog.querySelector('form')!.requestSubmit();
	await settle();
	expect(dialog.open).toBe(false);
	expect(row.value).toBe('ss://aes-256-gcm:secret@ss.example:8379');
	expect(badge()).toBe('Unsaved changes');
	expect(document.activeElement).toBe(row);
	expect(chain()).toContain('Hop 1 \u00b7 exit node ss://ss.example:8379');
});

test('the URL builder keeps its extra parameters field, and focus in it, while it is emptied', async () => {
	await render('#/rules/office');
	const row = target.querySelector<HTMLInputElement>('input[id^="exit-url-"]')!;
	type(row.id, 'socks5://hop-a.example:1080?foo=bar');
	click(button('Build\u2026', row.parentElement!)!);
	await settle();
	const dialog = target.querySelector<HTMLDialogElement>(
		'dialog[open][aria-labelledby="url-builder-title"]'
	)!;
	const extra = () => dialog.querySelector<HTMLInputElement>('#url-builder-extra');
	const preview = () => dialog.querySelector('output')!.textContent!.trim();
	expect(extra()?.value).toBe('foo=bar');
	extra()!.focus();
	type('url-builder-extra', '');
	expect(extra()).not.toBeNull();
	expect(document.activeElement).toBe(extra());
	expect(preview()).toBe('socks5://hop-a.example:1080');
	type('url-builder-extra', 'foo=baz');
	expect(preview()).toBe('socks5://hop-a.example:1080?foo=baz');
	click(button('Cancel', dialog));
	await settle();
});

test('the URL builder stacks any layers under the protocol, over any network', async () => {
	await render('#/rules/office');
	const row = await exitNodeRow();
	click(button('Build\u2026', row.parentElement!)!);
	await settle();
	const dialog = target.querySelector<HTMLDialogElement>(
		'dialog[open][aria-labelledby="url-builder-title"]'
	)!;
	const select = (id: string, value: string) => {
		const element = dialog.querySelector<HTMLSelectElement>('#' + id)!;
		element.value = value;
		element.dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
	};
	const value = (id: string) =>
		dialog.querySelector<HTMLInputElement | HTMLSelectElement>('#' + id)?.value;
	const preview = () => dialog.querySelector('output')!.textContent!.trim();
	const layers = () =>
		Array.from(
			dialog.querySelectorAll<HTMLSelectElement>(
				'[data-builder-stack] select[id^="url-builder-layer-"]'
			)
		).map((element) => element.value);
	const addLayer = async () => {
		click(button('Add layer', dialog)!);
		await settle();
	};
	const stackError = () => dialog.querySelector('#url-builder-stack-error')?.textContent?.trim();

	// Protocol, layers and network sit together, outermost first.
	const stack = dialog.querySelector('[data-builder-stack]')!;
	expect(Array.from(stack.querySelectorAll('select')).map((element) => element.id)).toEqual([
		'url-builder-protocol',
		'url-builder-network'
	]);
	expect(value('url-builder-network')).toBe('');
	await addLayer();
	expect(layers()).toEqual(['tls']);
	expect(document.activeElement?.id).toBe('url-builder-layer-0');
	await addLayer();
	select('url-builder-layer-1', 'zstd');
	await addLayer();
	select('url-builder-layer-2', 'snappy');
	expect(layers()).toEqual(['tls', 'zstd', 'snappy']);
	expect(preview()).toBe('socks5+tls+zstd+snappy://demo:placeholder@hop-a.example:1080');

	// Move snappy up, drop zstd.
	click(Array.from(stack.querySelectorAll<HTMLButtonElement>('button[aria-label="Up"]'))[2]);
	await settle();
	expect(layers()).toEqual(['tls', 'snappy', 'zstd']);
	click(Array.from(stack.querySelectorAll<HTMLButtonElement>('button[aria-label="Remove"]'))[2]);
	await settle();
	expect(layers()).toEqual(['tls', 'snappy']);
	choose(dialog.querySelector<HTMLInputElement>('#url-builder-opt-tls_skip_verify')!);
	expect(preview()).toBe(
		'socks5+tls+snappy://demo:placeholder@hop-a.example:1080?tls_skip_verify=true'
	);

	// QUIC needs datagrams: over TCP the stack does not fit.
	select('url-builder-layer-1', 'quic');
	select('url-builder-network', 'tcp');
	expect(stackError()).toBe('"quic" needs a datagram carrier beneath it.');
	expect(button('Use URL', dialog)?.disabled).toBe(true);
	select('url-builder-network', 'udp');
	expect(stackError()).toBeUndefined();
	expect(preview()).toBe(
		'socks5+tls+quic+udp://demo:placeholder@hop-a.example:1080?tls_skip_verify=true'
	);

	// Another protocol keeps the stack; HTTP straight over TLS is https on 443.
	select('url-builder-protocol', 'http');
	expect(layers()).toEqual(['tls', 'quic']);
	expect(value('url-builder-port')).toBe('443');
	type('url-builder-host', 'proxy.example');
	click(Array.from(stack.querySelectorAll<HTMLButtonElement>('button[aria-label="Remove"]'))[1]);
	await settle();
	select('url-builder-network', '');
	choose(dialog.querySelector<HTMLInputElement>('#url-builder-opt-tls_skip_verify')!);
	dialog.querySelector<HTMLInputElement>('#url-builder-opt-tls_skip_verify')!.checked = false;
	dialog
		.querySelector<HTMLInputElement>('#url-builder-opt-tls_skip_verify')!
		.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	expect(preview()).toBe('https://proxy.example:443');

	// A unix network takes a socket path in place of host and port.
	select('url-builder-protocol', 'ssh');
	click(Array.from(stack.querySelectorAll<HTMLButtonElement>('button[aria-label="Remove"]'))[0]);
	await settle();
	select('url-builder-network', 'unix');
	expect(value('url-builder-host')).toBeUndefined();
	expect(value('url-builder-port')).toBeUndefined();
	expect(dialog.querySelector('[role="status"]')?.textContent?.trim()).toBe(
		'An absolute socket path is required.'
	);
	type('url-builder-path', '/run/proxy.sock');
	expect(preview()).toBe('ssh+unix:///run/proxy.sock');
	dialog.querySelector('form')!.requestSubmit();
	await settle();
	expect(row.value).toBe('ssh+unix:///run/proxy.sock');

	// The stack is read back from the row.
	row.value = 'socks5+zstd+tls://h:1080';
	row.dispatchEvent(new Event('input', { bubbles: true }));
	flushSync();
	click(button('Build\u2026', row.parentElement!)!);
	await settle();
	expect(value('url-builder-protocol')).toBe('socks5');
	expect(layers()).toEqual(['zstd', 'tls']);
	click(button('Cancel', dialog));
	await settle();
});

test('the URL builder offers command and netcat hops with a single raw command field', async () => {
	await render('#/rules/office');
	const row = await exitNodeRow();
	const wand = button('Build\u2026', row.parentElement!)!;
	click(wand);
	await settle();
	const dialog = target.querySelector<HTMLDialogElement>(
		'dialog[open][aria-labelledby="url-builder-title"]'
	)!;
	const select = () => dialog.querySelector<HTMLSelectElement>('#url-builder-protocol')!;
	const pick = (name: string) => {
		select().value = name;
		select().dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
	};
	const command = () => dialog.querySelector<HTMLInputElement>('#url-builder-command')!;
	const fieldIds = () =>
		Array.from(
			dialog.querySelectorAll<HTMLElement>('[data-builder-fields] :is(input, select)')
		).map((element) => element.id);
	const preview = () => dialog.querySelector('output')!.textContent!.trim();
	const hint = () => dialog.querySelector('[role="status"]')?.textContent?.trim();

	pick('command');
	expect(fieldIds()).toEqual(['url-builder-command']);
	expect(dialog.querySelector('label[for="url-builder-command"]')?.textContent).toBe('Command');
	expect(command().placeholder).toBe('nc %h %p');
	expect(command().value).toBe('');
	expect(preview()).toBe('cmd:');
	expect(button('Use URL', dialog)?.disabled).toBe(true);
	expect(hint()).toBe('A command is required.');
	type('url-builder-command', 'ssh -W %h:%p jump');
	expect(preview()).toBe('cmd:ssh -W %h:%p jump');
	expect(button('Use URL', dialog)?.disabled).toBe(false);
	expect(hint()).toBe('');
	dialog.querySelector('form')!.requestSubmit();
	await settle();
	expect(dialog.open).toBe(false);
	expect(row.value).toBe('cmd:ssh -W %h:%p jump');

	click(wand);
	await settle();
	expect(select().value).toBe('command');
	expect(command().value).toBe('ssh -W %h:%p jump');

	pick('netcat');
	expect(fieldIds()).toEqual(['url-builder-command']);
	expect(dialog.querySelector('label[for="url-builder-command"]')?.textContent).toBe(
		'Execution prefix'
	);
	expect(command().placeholder).toBe('ssh jump');
	expect(preview()).toBe('nc:');
	expect(button('Use URL', dialog)?.disabled).toBe(false);
	expect(hint()).toBe('');
	type('url-builder-command', 'ssh jump');
	expect(preview()).toBe('nc:ssh jump');
	dialog.querySelector('form')!.requestSubmit();
	await settle();
	expect(row.value).toBe('nc:ssh jump');

	click(wand);
	await settle();
	expect(select().value).toBe('netcat');
	expect(command().value).toBe('ssh jump');
	click(button('Cancel', dialog));
	await settle();
	expect(row.value).toBe('nc:ssh jump');

	await save();
	expect((writes()[0].body as Rule).forward.way).toEqual([
		{ lb: ['nc:ssh jump'] },
		{ lb: ['ssh://ops@bastion.example:22', 'ssh://ops@bastion-2.example:22'] }
	]);
});
