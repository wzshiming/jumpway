import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { rulesFixture, snapshotFixture, statusFixture, summaryOf } from '../e2e/fixtures/api';
import App from './App.svelte';
import { router } from './lib/router.svelte';
import { toasts } from './lib/toast.svelte';
import { click, json, settle, stubMobile } from './test/libHarness';

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let requests: string[];

function stubApi(overrides: Record<string, () => Response | Promise<Response>> = {}) {
	requests = [];
	vi.stubGlobal(
		'fetch',
		vi.fn((url: string) => {
			requests.push(url);
			const override = overrides[url];
			if (override) return Promise.resolve().then(override);
			switch (url) {
				case '/apis/configs/status':
					return Promise.resolve(json(statusFixture));
				case '/apis/configs/rules':
					return Promise.resolve(json(rulesFixture));
				case '/apis/stats':
					return Promise.resolve(json(snapshotFixture));
				case '/apis/stats/summary':
					return Promise.resolve(json(summaryOf(snapshotFixture)));
			}
			return Promise.resolve(new Response('not found', { status: 404 }));
		})
	);
}

function render() {
	target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target });
	flushSync();
}

function teardown() {
	if (app) unmount(app);
	app = null;
	target?.remove();
}

const prompt = () =>
	target.querySelector<HTMLDialogElement>('dialog[open]:not(#navigation-drawer)');

beforeEach(() => {
	vi.useFakeTimers();
	history.replaceState(null, '', '/');
	stubApi();
});

afterEach(() => {
	teardown();
	toasts.clear();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
	localStorage.clear();
	document.documentElement.removeAttribute('data-theme');
	document.documentElement.lang = 'en';
	document.body.innerHTML = '';
});

test('below the desktop breakpoint the drawer opens from the header, navigates, and closes on Escape', async () => {
	stubMobile();
	render();
	expect(target.querySelector('aside')).toBeNull();
	const menu = target.querySelector<HTMLButtonElement>('header button[aria-expanded]')!;
	const dialog = target.querySelector<HTMLDialogElement>('dialog#navigation-drawer')!;
	expect(dialog.open).toBe(false);
	menu.focus();
	click(menu);
	flushSync();
	expect(dialog.open).toBe(true);
	expect(menu.getAttribute('aria-expanded')).toBe('true');
	click(dialog.querySelector('nav a[href="#/hosts"]')!);
	await settle();
	expect(location.hash).toBe('#/hosts');
	expect(target.querySelector('h1')?.textContent).toBe('Proxy Servers');
	expect(dialog.open).toBe(false);
	expect(document.activeElement).toBe(menu);

	click(menu);
	flushSync();
	expect(dialog.open).toBe(true);
	// The browser closes a modal dialog on Escape and fires close.
	dialog.open = false;
	dialog.dispatchEvent(new Event('close'));
	flushSync();
	expect(menu.getAttribute('aria-expanded')).toBe('false');
	expect(document.activeElement).toBe(menu);
});

test('a dirty navigation from the drawer is owned once: cancel keeps it open, confirm closes it and returns focus', async () => {
	stubMobile();
	render();
	await settle();
	let asked = 0;
	const unregister = router.registerLeaveGuard(() => {
		asked++;
		return true;
	});
	const navigate = vi.spyOn(router, 'navigate');
	const menu = target.querySelector<HTMLButtonElement>('header button[aria-expanded]')!;
	const drawer = target.querySelector<HTMLDialogElement>('dialog#navigation-drawer')!;
	menu.focus();
	click(menu);
	flushSync();
	expect(drawer.open).toBe(true);

	click(drawer.querySelector('nav a[href="#/hosts"]')!);
	await settle();
	expect(navigate).toHaveBeenCalledTimes(1);
	expect(asked).toBe(1);
	let question = prompt()!;
	expect(question.textContent).toContain('Discard unsaved changes?');
	click(question.querySelectorAll('button')[0]);
	await settle();
	expect(location.hash).toBe('#/');
	expect(drawer.open).toBe(true);
	expect(prompt()).toBeNull();

	click(drawer.querySelector('nav a[href="#/hosts"]')!);
	await settle();
	expect(navigate).toHaveBeenCalledTimes(2);
	expect(asked).toBe(2);
	question = prompt()!;
	click(question.querySelectorAll('button')[1]);
	await settle();
	expect(location.hash).toBe('#/hosts');
	expect(target.querySelector('h1')?.textContent).toBe('Proxy Servers');
	expect(drawer.open).toBe(false);
	expect(document.activeElement).toBe(menu);
	expect(navigate).toHaveBeenCalledTimes(2);
	unregister();
});
