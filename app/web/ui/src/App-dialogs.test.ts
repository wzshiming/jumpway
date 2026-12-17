import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { rulesFixture, snapshotFixture, statusFixture, summaryOf } from '../e2e/fixtures/api';
import App from './App.svelte';
import { confirm } from './lib/confirm';
import { toasts } from './lib/toast.svelte';
import { click, json, settle } from './test/libHarness';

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

test('confirm() opens the dialog, focuses the safe answer for danger and resolves once', async () => {
	render();
	const button = target.querySelector<HTMLButtonElement>('nav a')!;
	button.focus();
	const answer = confirm({ message: 'Delete rule "office"?', danger: true });
	await settle();
	const dialog = target.querySelector<HTMLDialogElement>('dialog[open]')!;
	expect(dialog.textContent).toContain('Delete rule "office"?');
	const [cancel, ok] = Array.from(dialog.querySelectorAll('button'));
	expect(document.activeElement).toBe(cancel);
	expect(ok.className).toContain('btn-danger');
	// A second question while one is open is refused instead of stacking.
	await expect(confirm({ message: 'again' })).resolves.toBe(false);
	click(ok);
	await expect(answer).resolves.toBe(true);
	expect(dialog.open).toBe(false);
	expect(document.activeElement).toBe(button);

	const dismissed = confirm({ message: 'Reset statistics for all rules?' });
	await settle();
	expect(document.activeElement?.textContent?.trim()).toBe('Confirm');
	// Escape: the browser removes `open` first, then fires close.
	dialog.open = false;
	dialog.dispatchEvent(new Event('close'));
	await expect(dismissed).resolves.toBe(false);

	const orphan = confirm({ message: 'unmounting' });
	await settle();
	teardown();
	await expect(orphan).resolves.toBe(false);
});

test('the close event queued by the previous answer does not settle the next question', async () => {
	render();
	const opener = target.querySelector<HTMLElement>('nav a')!;
	opener.focus();
	const first = confirm({ message: 'first question' });
	await settle();
	const dialog = prompt()!;
	click(dialog.querySelectorAll('button')[1]);
	await expect(first).resolves.toBe(true);
	expect(dialog.open).toBe(false);

	let answer: boolean | null = null;
	const second = confirm({ message: 'second question' }).then((value) => (answer = value));
	await settle();
	expect(dialog.open).toBe(true);
	expect(dialog.textContent).toContain('second question');
	// dialog.close() from the first answer delivers its close event only now, after the reopen.
	dialog.dispatchEvent(new Event('close'));
	await settle();
	expect(dialog.open).toBe(true);
	expect(dialog.textContent).toContain('second question');
	expect(answer).toBeNull();

	click(dialog.querySelectorAll('button')[0]);
	await second;
	expect(answer).toBe(false);
	expect(dialog.open).toBe(false);
	expect(document.activeElement).toBe(opener);

	// A genuine Escape after a reopen still counts as "no".
	const third = confirm({ message: 'third question' });
	await settle();
	expect(dialog.open).toBe(true);
	dialog.open = false;
	dialog.dispatchEvent(new Event('close'));
	await expect(third).resolves.toBe(false);
	expect(document.activeElement).toBe(opener);
});

test('toasts render with live-region roles and can be dismissed', () => {
	render();
	toasts.success('Saved and applied.');
	toasts.error('boom');
	flushSync();
	const host = target.querySelector('[aria-label="Notifications"]')!;
	expect(host.querySelector('[role="status"]')?.textContent).toContain('Saved and applied.');
	const alert = host.querySelector('[role="alert"]')!;
	expect(alert.textContent).toContain('boom');
	click(alert.querySelector('button[aria-label="Dismiss"]')!);
	flushSync();
	expect(host.querySelector('[role="alert"]')).toBeNull();
	expect(toasts.list).toHaveLength(1);
});

test('the tooltip host follows the hovered control and stays inside the viewport', async () => {
	render();
	const owner = target.querySelector<HTMLButtonElement>('[aria-label="Dark"]')!;
	vi.spyOn(owner, 'getBoundingClientRect').mockReturnValue({
		left: 1000,
		right: 1032,
		top: 500,
		bottom: 532,
		width: 32,
		height: 32
	} as DOMRect);
	Object.defineProperty(document.documentElement, 'clientWidth', {
		configurable: true,
		value: 1024
	});
	Object.defineProperty(document.documentElement, 'clientHeight', {
		configurable: true,
		value: 768
	});
	const width = vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(120);
	const height = vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(24);
	owner.dispatchEvent(new Event('pointerenter'));
	flushSync();
	const tip = target.parentElement!.querySelector<HTMLElement>('#tooltip')!;
	expect(tip.textContent?.trim()).toBe('Dark');
	// The tooltip is the button's own name, so it describes nothing.
	expect(owner.hasAttribute('aria-describedby')).toBe(false);
	expect(tip.style.left).toBe('896px');
	expect(tip.style.top).toBe('538px');
	owner.dispatchEvent(new Event('pointerleave'));
	await settle();
	expect(document.getElementById('tooltip')).toBeNull();
	width.mockRestore();
	height.mockRestore();
	delete (document.documentElement as { clientWidth?: unknown }).clientWidth;
	delete (document.documentElement as { clientHeight?: unknown }).clientHeight;
});

test('the tooltip is a manual popover so it paints above a modal drawer', async () => {
	// jsdom has no Popover API; the host must promote itself whenever the browser offers it.
	const showPopover = vi.fn();
	Object.defineProperty(HTMLElement.prototype, 'showPopover', {
		configurable: true,
		value: showPopover
	});
	try {
		render();
		const owner = target.querySelector<HTMLButtonElement>('[aria-label="Dark"]')!;
		owner.dispatchEvent(new Event('pointerenter'));
		flushSync();
		const tip = document.getElementById('tooltip')!;
		expect(tip.getAttribute('popover')).toBe('manual');
		expect(showPopover).toHaveBeenCalledTimes(1);
		expect(showPopover.mock.instances[0]).toBe(tip);
		// Re-anchoring keeps the same open popover; a fresh element opens again.
		const other = target.querySelector<HTMLButtonElement>('[aria-label="Light"]')!;
		other.dispatchEvent(new Event('pointerenter'));
		flushSync();
		expect(document.getElementById('tooltip')).toBe(tip);
		expect(showPopover).toHaveBeenCalledTimes(1);
		other.dispatchEvent(new Event('pointerleave'));
		await settle();
		expect(document.getElementById('tooltip')).toBeNull();
		owner.dispatchEvent(new Event('pointerenter'));
		flushSync();
		expect(showPopover).toHaveBeenCalledTimes(2);
	} finally {
		delete (HTMLElement.prototype as { showPopover?: unknown }).showPopover;
	}
});
