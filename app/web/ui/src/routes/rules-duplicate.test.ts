import { unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import type { Address, Rule } from '../lib/types';
import {
	LEGACY,
	click,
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

// Duplicating: #/new?rule=<name> opens a dirty copy; the stored rules pre-check names and addresses.

let target: HTMLElement;
let app: MountedApp | null = null;
let rules: Rule[];
let webUI: Address;
let calls: Call[];
let fail: ApiState['fail'];
let delay: ApiState['delay'];

const { writes, requested } = callLog(() => calls);
const { field, type, button, form, confirmDialog, badge, inputs, chain, errorText } = rulesDom(
	() => target
);

function stubApi() {
	({ rules, webUI, calls, fail, delay } = freshApi());
	stubFetch(() => ({ rules, webUI, calls, fail, delay }));
}

async function render(hash: string) {
	({ target, app } = await mountApp(hash));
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

test('#/new?rule= copies the source under a free "-copy" name, dirty from the start, and POSTs it once its port is free', async () => {
	rules.push({ name: 'office-copy', listen: { host: '127.0.0.1', port: 18150 }, forward: {} });
	await render('#/new?rule=office');
	expect(target.querySelector('h1')?.textContent).toBe('New rule');
	expect(requested('GET /apis/configs/rules/office')).toBe(1);
	expect(inputs()).toMatchObject({
		'rule-name': 'office-copy-2',
		'listen-host': '127.0.0.1',
		'listen-port': '18097'
	});
	expect(chain().join(' ')).toContain('socks5://hop-a.example:1080');
	expect(badge()).toBe('Unsaved changes');
	expect(button('Delete')).toBeUndefined();
	expect(button('Duplicate rule')).toBeUndefined();

	// The source still holds the port: no request leaves until it changes.
	await save();
	expect(writes()).toEqual([]);
	expect(errorText('listen-port')).toBe('Already used by rule "office".');
	expect(document.activeElement).toBe(field('listen-port'));
	type('listen-port', '18197');
	expect(errorText('listen-port')).toBeNull();
	await save();
	expect(writes()).toEqual([
		{
			method: 'POST',
			url: '/apis/configs/rules',
			body: {
				name: 'office-copy-2',
				listen: { host: '127.0.0.1', port: 18197, protocols: LEGACY },
				forward: {
					way: [
						{ lb: ['socks5://demo:placeholder@hop-a.example:1080'] },
						{ lb: ['ssh://ops@bastion.example:22', 'ssh://ops@bastion-2.example:22'] }
					]
				}
			}
		}
	]);
	expect(location.hash).toBe('#/rules/office-copy-2');
	expect(target.querySelector('h1')?.textContent).toBe('office-copy-2');
	expect(badge()).toBeNull();
	expect(rules.find((rule) => rule.name === 'office')?.listen.port).toBe(18097);
});

test('a copy whose source is gone shows the not-found state with a way back; the name falls back to "-copy" when the list fails', async () => {
	await render('#/new?rule=ghost');
	expect(target.querySelector('h1')?.textContent).toBe('New rule');
	const banner = target.querySelector('main [role="alert"]')!;
	expect(banner.textContent).toContain('Rule "ghost" was not found.');
	expect(banner.querySelector('a[href="#/"]')?.textContent?.trim()).toBe('Rules');
	expect(form()).toBeNull();
	expect(badge()).toBeNull();

	unmount(app!);
	app = null;
	target.remove();
	fail.set('GET /apis/configs/rules', 'boom');
	await render('#/new?rule=lab');
	expect(inputs()).toMatchObject({ 'rule-name': 'lab-copy', 'listen-username': 'demo' });
	expect(badge()).toBe('Unsaved changes');
});

test('the editor duplicates through the router: a clean rule opens its copy at once, a dirty one asks first', async () => {
	await render('#/rules/mirror');
	click(button('Duplicate rule'));
	await settle();
	expect(location.hash).toBe('#/new?rule=mirror');
	expect(target.querySelector('h1')?.textContent).toBe('New rule');
	expect(inputs()).toMatchObject({ 'rule-name': 'mirror-copy', 'target-port': '5432' });
	expect(badge()).toBe('Unsaved changes');

	// Leaving the copy is guarded like any dirty draft.
	click(button('Cancel', form()!));
	await settle();
	expect(confirmDialog()?.textContent).toContain('Discard unsaved changes?');
	click(confirmDialog()!.querySelectorAll('button')[1]);
	await settle();
	expect(location.hash).toBe('#/');

	click(target.querySelector('main article a[href="#/rules/lab"]'));
	await settle();
	type('rule-name', 'lab-2');
	click(button('Duplicate rule'));
	await settle();
	expect(confirmDialog()?.textContent).toContain('Discard unsaved changes?');
	click(confirmDialog()!.querySelectorAll('button')[0]);
	await settle();
	expect(location.hash).toBe('#/rules/lab');
	expect(inputs()).toMatchObject({ 'rule-name': 'lab-2' });
	expect(writes()).toEqual([]);
});
