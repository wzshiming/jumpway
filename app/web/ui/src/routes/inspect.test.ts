import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import App from '../App.svelte';
import { geo } from '../lib/geo.svelte';
import { router } from '../lib/router.svelte';
import { statsSummary } from '../lib/stats.svelte';
import type { GeoLocation } from '../lib/types';
import {
	type ApiState,
	NOW,
	json,
	settle,
	compact,
	click,
	pageQueries,
	resetGlobals,
	stubApi
} from '../test/statsHarness';

// The detail card that addresses, rule links and processes open.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let api: ApiState;

const { button, confirmDialog, rows } = pageQueries(() => target);

async function render(hash: string) {
	history.replaceState(null, '', '/' + hash);
	target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target });
	flushSync();
	await settle();
}

beforeEach(() => {
	vi.useFakeTimers();
	vi.setSystemTime(NOW);
	api = stubApi();
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	resetGlobals();
});

test('addresses, rule links and processes open one detail card: what a domain resolves to, where an IP is, a rule state and a process', async () => {
	geo.reset();
	const base = globalThis.fetch;
	vi.stubGlobal(
		'fetch',
		vi.fn(async (url: string, init?: RequestInit) => {
			if (url === '/apis/geo') {
				const { addresses } = JSON.parse(String(init?.body)) as { addresses: string[] };
				const known: Record<string, GeoLocation> = {
					'example.com': {
						status: 'found',
						scope: 'public',
						ip: '93.184.215.14',
						// Listed twice, as an A and an IPv4-mapped AAAA record would be: shown once.
						resolved: ['93.184.215.14', '10.9.8.7', '93.184.215.14'],
						country: 'US'
					},
					'93.184.215.14': {
						status: 'found',
						scope: 'public',
						ip: '93.184.215.14',
						country: 'US',
						asn: 15133,
						org: 'Edgecast',
						names: ['example.com']
					},
					'10.9.8.7': { status: 'local', scope: 'private', ip: '10.9.8.7' },
					'127.0.0.1': { status: 'local', scope: 'loopback', ip: '127.0.0.1' }
				};
				return json({
					locations: Object.fromEntries(
						addresses
							.filter((address) => known[address])
							.map((address) => [address, known[address]])
					)
				});
			}
			if (url === '/apis/processes')
				return json({
					processes: [
						{
							pid: 4242,
							name: 'curl',
							exe: '/usr/bin/curl',
							counts: { proxied: 1, jumpway: 0, direct: 0, local: 0, listen: 0, self: 0 },
							sockets: []
						}
					],
					unattributed: 0
				});
			return base(url, init);
		})
	);
	await render('#/connections');
	await settle();
	const card = () => target.querySelector<HTMLElement>('#inspect');
	const curl = rows('main [data-connection]')[2];

	// The header text toggles the item, so its tag opens the card; focus shows the card of a domain
	// name: every address it resolves to, each with its own place.
	expect(curl.querySelector('[data-target]')?.tagName).toBe('SPAN');
	const domain = curl.querySelector<HTMLElement>('[data-header-identity] [data-geo]')!;
	expect(domain.getAttribute('aria-haspopup')).toBe('dialog');
	domain.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
	flushSync();
	await settle();
	expect(card()?.getAttribute('role')).toBe('dialog');
	expect(card()?.getAttribute('aria-label')).toBe('Details: example.com:443');
	expect(domain.getAttribute('aria-expanded')).toBe('true');
	expect(compact(card()!.querySelector('[data-inspect-kind]'))).toBe('Domain name · Port 443');
	const resolved = Array.from(card()!.querySelectorAll('[data-inspect-resolved] li')).map(compact);
	expect(resolved).toEqual(['93.184.215.14 example.com 🇺🇸 US AS15133 Edgecast', '10.9.8.7 LAN']);
	document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
	flushSync();
	expect(card()).toBeNull();
	expect(domain.getAttribute('aria-expanded')).toBe('false');

	// A click pins the card of an IP address: its network, until a click elsewhere.
	click(curl.querySelector('[data-client] [data-geo]'));
	await settle();
	expect(compact(card()!.querySelector('[data-inspect-kind]'))).toBe('IP address · Port 18094');
	expect(compact(card()!.querySelector('[data-inspect-value]'))).toBe('127.0.0.1');
	expect(compact(card()!.querySelector('[data-inspect-scope]'))).toBe(
		'This machine (127.0.0.0/8, ::1)'
	);
	expect(button('Close details', card()!)).toBeDefined();
	document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
	flushSync();
	expect(card()).toBeNull();

	// A rule link's card: its state and where to go next; the link itself still navigates.
	const rule = curl.querySelector<HTMLElement>('[data-rule-link]')!;
	rule.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
	flushSync();
	expect(card()?.dataset.inspect).toBe('rule');
	expect(compact(card()!.querySelector('[data-inspect-value]'))).toBe('office');
	expect(card()!.querySelector('[data-state]')).not.toBeNull();
	expect(
		Array.from(card()!.querySelectorAll('nav a')).map((link) => link.getAttribute('href'))
	).toEqual(['#/rules/office', '#/stats?rule=office', '#/connections?rule=office']);
	// Its traffic is the rule's totals, polled while the card is open: not the snapshot of the page.
	expect(statsSummary.active).toBe(true);
	await settle();
	expect(compact(card()!.querySelector('[data-inspect-traffic]'))).toMatch(/^↑ .+ · ↓ .+$/);
	rule.dispatchEvent(new FocusEvent('focusout', { bubbles: true }));
	await vi.advanceTimersByTimeAsync(500);
	expect(card()).toBeNull();
	expect(statsSummary.active).toBe(false);

	// A process: its executable and how its sockets are routed, polled only while the card is open.
	const pid = curl.querySelector<HTMLElement>('[data-process-link] [data-process-pid]')!;
	expect(pid.getAttribute('aria-label')).toBe('Details: curl (4242)');
	click(pid);
	await settle();
	expect(card()?.dataset.inspect).toBe('process');
	expect(compact(card()!.querySelector('[data-inspect-pid]'))).toBe('4242');
	expect(compact(card()!.querySelector('[data-inspect-exe]'))).toBe('/usr/bin/curl');
	expect(compact(card()!.querySelector('[data-inspect-routes]'))).toBe('Proxied 1');
	click(curl.querySelector('[data-process-link] [data-process-pid]'));
	expect(card()).toBeNull();
	geo.reset();
});

test('a rule card reads the configuration: a disabled rule says so, not that it is unknown or missing', async () => {
	api.rules.find((rule) => rule.name === 'office')!.disabled = true;
	// The runtime lists only enabled rules.
	api.status.rules = api.status.rules?.filter((rule) => rule.name !== 'office');
	await render('#/connections');
	const card = () => target.querySelector<HTMLElement>('#inspect');
	const rule = rows('main [data-connection]')[2].querySelector<HTMLElement>('[data-rule-link]')!;
	rule.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
	flushSync();
	await settle();
	expect(card()?.dataset.inspect).toBe('rule');
	expect(card()!.querySelector('[data-state]')?.getAttribute('data-state')).toBe('disabled');
	expect(compact(card()!.querySelector('[data-state]'))).toBe('Disabled');
	expect(card()!.querySelector('[data-inspect-missing]')).toBeNull();
});

test('a pinned card takes focus: Escape, its close button and Tab out of either end give focus back to the trigger, which does not open it again', async () => {
	await render('#/connections');
	const card = () => target.querySelector<HTMLElement>('#inspect');
	const trigger = rows('main [data-connection]')[2].querySelector<HTMLElement>(
		'[data-process-link] [data-process-pid]'
	)!;
	const pin = async () => {
		trigger.focus();
		click(trigger);
		await settle();
		expect(card()?.dataset.inspect).toBe('process');
		expect(document.activeElement).toBe(card());
	};
	const key = (on: Element, init: KeyboardEventInit) => {
		const event = new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init });
		on.dispatchEvent(event);
		flushSync();
		return event;
	};
	const closedOnTrigger = () => {
		expect(card()).toBeNull();
		expect(document.activeElement).toBe(trigger);
		expect(trigger.getAttribute('aria-expanded')).toBe('false');
	};

	await pin();
	key(card()!, { key: 'Escape' });
	closedOnTrigger();

	await pin();
	const close = button('Close details', card()!)!;
	close.focus();
	click(close);
	closedOnTrigger();

	// Shift+Tab from the start stops on the trigger; Tab from the end goes on past it.
	await pin();
	expect(key(card()!, { key: 'Tab', shiftKey: true }).defaultPrevented).toBe(true);
	closedOnTrigger();
	await pin();
	const link = card()!.querySelector<HTMLElement>('a[href="#/processes"]')!;
	link.focus();
	expect(key(link, { key: 'Tab' }).defaultPrevented).toBe(false);
	closedOnTrigger();

	// Inside the card Tab moves as usual; focus moving on to the page closes it.
	await pin();
	expect(key(card()!, { key: 'Tab' }).defaultPrevented).toBe(false);
	expect(card()).not.toBeNull();
	const elsewhere = target.querySelector<HTMLElement>('main button')!;
	elsewhere.focus();
	flushSync();
	expect(card()).toBeNull();
});

test('a link in a detail card goes through the router: leaving unsaved changes asks in the app, not with a browser prompt', async () => {
	await render('#/connections');
	const card = () => target.querySelector<HTMLElement>('#inspect');
	const prompt = vi.spyOn(window, 'confirm').mockReturnValue(true);
	const unguard = router.registerLeaveGuard(() => true);
	const rule = rows('main [data-connection]')[2].querySelector<HTMLElement>('[data-rule-link]')!;
	rule.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
	flushSync();
	const edit = card()!.querySelector<HTMLAnchorElement>('a[href="#/rules/office"]')!;
	const event = new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 });
	edit.dispatchEvent(event);
	flushSync();
	expect(event.defaultPrevented).toBe(true);
	await settle();
	expect(confirmDialog()?.textContent).toContain('Discard unsaved changes?');
	click(confirmDialog()!.querySelectorAll('button')[1]);
	await settle();
	expect(location.hash).toBe('#/rules/office');
	expect(prompt).not.toHaveBeenCalled();
	unguard();
	prompt.mockRestore();
});
