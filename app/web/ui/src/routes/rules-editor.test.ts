import { unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { GEO_TYPING_DELAY_MS, geo } from '../lib/geo.svelte';
import type { Address, Rule } from '../lib/types';
import {
	click,
	choose,
	settle,
	freshApi,
	mountApp,
	resetApp,
	rulesDom,
	stubFetch,
	type ApiState,
	type Call,
	type MountedApp
} from '../test/rulesHarness';

// The rule editor page itself: its empty and loading states, the footer, the
// sections and bands, field defaults and the live route preview.

let target: HTMLElement;
let app: MountedApp | null = null;
let rules: Rule[];
let webUI: Address;
let calls: Call[];
let fail: ApiState['fail'];
let delay: ApiState['delay'];
const { field, type, toggle, form, kind, mode, group, bands, chain } = rulesDom(() => target);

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

test('an unknown rule name renders its empty state with a way back to the overview', async () => {
	await render('#/rules/ghost');
	const banner = target.querySelector('main [role="alert"]')!;
	expect(banner.textContent).toContain('Rule "ghost" was not found.');
	expect(banner.querySelector('a[href="#/"]')?.textContent?.trim()).toBe('Rules');
	expect(form()).toBeNull();
});

test('the editor footer is the shared save area: an iconed Save & Apply submit, Cancel, Duplicate and Delete as plain buttons, one dirty badge', async () => {
	await render('#/rules/office');
	const bar = target.querySelector<HTMLElement>('main form [data-form-actions]');
	if (!bar) throw new Error('missing form actions');
	expect(bar.className).toContain('sticky');
	const primary = bar.querySelector<HTMLButtonElement>('button[type="submit"]')!;
	expect(primary.textContent?.trim()).toBe('Save & Apply');
	expect(primary.className).toContain('btn-primary');
	expect(primary.querySelector('svg')).not.toBeNull();
	expect(
		Array.from(bar.querySelectorAll<HTMLButtonElement>('button:not([type="submit"])')).map(
			(element) => [element.textContent?.trim(), element.type, element.className]
		)
	).toEqual([
		['Cancel', 'button', 'btn btn-secondary'],
		['Duplicate rule', 'button', 'btn btn-secondary'],
		['Delete', 'button', 'btn btn-danger']
	]);
	expect(bar.querySelector('[role="status"]')).toBeNull();
	type('listen-port', '18197');
	expect(bar.querySelector('[role="status"]')?.textContent?.trim()).toBe('Unsaved changes');
	expect(target.querySelectorAll('main [role="status"]')).toHaveLength(1);
});

test('the editor follows a connection: General with the rule kind, the entry, the forward target and the route, whose way out a proxy rule forks', async () => {
	await render('#/rules/office');
	expect(bands()).toEqual(['General', 'Entry', 'Route']);
	// The route is drawn as a map of the ways of the rule, read down: above this machine the hops
	// the port is opened through, below it the exit chain, each hop picked on it to be edited
	// beside it. A plus before a place adds a hop there. The way out of a proxy rule can fork
	// anywhere along it: beside each of its pluses a fork forks it there. Until a route
	// forks it there is no fork to show.
	const pluses = () =>
		Array.from(group('Route')!.querySelectorAll('[data-way-map] [data-gap]')).map((gap) =>
			Array.from(gap.querySelectorAll('button')).map((plus) => plus.getAttribute('aria-label'))
		);
	expect(pluses()).toEqual([
		['Add after the clients'],
		['Add after this machine', 'Fork after this machine'],
		['Add after hop 2', 'Fork after hop 2'],
		['Add after hop 1', 'Fork after hop 1']
	]);
	expect(group('Route')!.querySelector('[data-way-end="fork"]')).toBeNull();
	expect(group('Route')!.querySelector('[data-route]')).toBeNull();
	const general = group('General')!;
	expect(
		Array.from(general.querySelectorAll('input')).map(
			(input) => input.id || (input.name ? `${input.name}=${input.value}` : input.type)
		)
	).toEqual(['rule-name', 'checkbox', 'mode=proxy', 'mode=forward']);
	expect(general.querySelector('input[role="switch"]')).not.toBeNull();
	expect(
		Array.from(general.querySelectorAll('legend, label[for="rule-name"]')).map((node) =>
			node.textContent?.trim()
		)
	).toEqual(['General', 'Rule name', 'What this rule does']);
	// Each kind is named by its title alone and described by the sentence under it.
	const proxy = mode('proxy');
	expect(document.getElementById(proxy.getAttribute('aria-labelledby')!)?.textContent?.trim()).toBe(
		'Proxy'
	);
	expect(
		document.getElementById(mode('forward').getAttribute('aria-describedby')!)?.textContent
	).toMatch(/one fixed address/);
	expect(
		Array.from(group('Entry')!.querySelectorAll('input[name="listen-kind"]')).map((input) =>
			input.closest('label')?.textContent?.trim()
		)
	).toEqual(['Port on this machine', 'Virtual channel']);
	expect(group('Route')!.querySelector('input[type="radio"]')).toBeNull();
	expect(group('Forward target')).toBeUndefined();
	// A forward delivers to one address: its way does not fork, and a plus adds a hop.
	choose(mode('forward'));
	expect(bands()).toEqual(['General', 'Entry', 'Forward target', 'Route']);
	expect(pluses()).toEqual([
		['Add after the clients'],
		['Add after this machine'],
		['Add after hop 2'],
		['Add after hop 1']
	]);
	expect(group('Forward target')!.querySelectorAll('input[name="target-kind"]')).toHaveLength(2);
	// A virtual target hands connections to another rule, so no hop leads there; a virtual channel
	// is not opened through hops either.
	choose(kind('target', 'virtual'));
	expect(bands()).toEqual(['General', 'Entry', 'Forward target', 'Route']);
	expect(pluses()).toEqual([['Add after the clients']]);
	choose(kind('listen', 'virtual'));
	expect(pluses()).toEqual([]);
	expect(group('Entry')!.querySelector('#listen-virtual')).not.toBeNull();
	expect(group('Entry')!.querySelector('#listen-port')).toBeNull();
});

test('per-protocol credentials are folded until a rule uses them', async () => {
	await render('#/rules/office');
	const folded = (summary: string) =>
		Array.from(form()!.querySelectorAll('details')).find(
			(details) => details.querySelector('summary')?.textContent?.trim() === summary
		);
	const perProtocol = folded('Different credentials per protocol')!;
	expect(perProtocol.querySelector('#protocol-http-custom')).not.toBeNull();
	expect(perProtocol.open).toBe(false);
	// Opening or closing is left to the user once rendered.
	toggle('protocol-http-custom', true);
	expect(perProtocol.open).toBe(false);
});

test('editing a rule shows field skeletons behind a busy wrapper until the rule answers', async () => {
	let release!: () => void;
	delay.set(
		'GET /apis/configs/rules/office',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await render('#/rules/office');
	expect(form()).toBeNull();
	const wrapper = target.querySelector<HTMLElement>('main [aria-busy="true"]');
	expect(wrapper).not.toBeNull();
	expect(
		Array.from(wrapper!.querySelectorAll('.sr-only')).some(
			(element) => element.textContent?.trim() === 'Loading...'
		)
	).toBe(true);
	const bars = Array.from(wrapper!.querySelectorAll('[data-skeleton]'));
	expect(bars.length).toBeGreaterThanOrEqual(4);
	expect(bars.every((bar) => bar.getAttribute('aria-hidden') === 'true')).toBe(true);
	expect(wrapper!.querySelectorAll('.band').length).toBeGreaterThanOrEqual(2);
	release();
	await settle();
	expect(target.querySelectorAll('main [data-skeleton]')).toHaveLength(0);
	expect(target.querySelector('main [aria-busy="true"]')).toBeNull();
	expect(field('rule-name').value).toBe('office');
});

test('fields with a default offer a reset: the listen address, the shared and per-protocol credentials and the target host', async () => {
	await render('#/rules/office');
	const resets = () =>
		Array.from(form()!.querySelectorAll('[data-reset]')).map((node) =>
			node.getAttribute('aria-label')
		);
	// office listens on a port of its own; everything else is at its default.
	expect(resets()).toEqual(['Reset Port to its default']);
	type('listen-host', '0.0.0.0');
	type('listen-username', 'demo');
	type('listen-password', 'secret');
	expect(resets()).toEqual([
		'Reset Host to its default',
		'Reset Port to its default',
		'Reset Username to its default',
		'Reset Password to its default'
	]);
	click(form()!.querySelector('[aria-label="Reset Host to its default"]'));
	expect(field('listen-host').value).toBe('127.0.0.1');
	click(form()!.querySelector('[aria-label="Reset Username to its default"]'));
	expect(field('listen-username').value).toBe('');
	click(form()!.querySelector('[aria-label="Reset Port to its default"]'));
	expect(field('listen-port').value).toBe('0');
	expect(resets()).toEqual(['Reset Password to its default']);

	// A custom credential row resets on its own, as does a forward rule's target host.
	toggle('protocol-socks5-custom', true);
	type('protocol-socks5-username', 'socks');
	expect(resets()).toContain('Reset Username to its default');
	choose(mode('forward'));
	type('target-host', '10.0.0.5');
	click(form()!.querySelector('#target-host')!.closest('.min-w-0')!.querySelector('[data-reset]'));
	expect(field('target-host').value).toBe('');
	// The target port has no default to go back to: a forward rule has to name one.
	type('target-port', '8080');
	expect(
		form()!.querySelector('#target-port')!.closest('.min-w-0')!.querySelector('[data-reset]')
	).toBeNull();
});

test('the map says the target as it is typed, and looks it up once the typing rests', async () => {
	geo.reset();
	await render('#/new');
	const lookups = () =>
		calls
			.filter((call) => call.url === '/apis/geo')
			.flatMap((call) => (call.body as { addresses: string[] }).addresses);
	choose(target.querySelector<HTMLInputElement>('input[name="mode"][value="forward"]')!);
	type('target-port', '443');
	for (const value of ['e', 'ex', 'exa', 'example.org']) {
		type('target-host', value);
		await vi.advanceTimersByTimeAsync(100);
	}
	expect(chain().at(-1)).toBe('direct Target example.org:443');
	expect(lookups().filter((address) => /^e/.test(address))).toEqual([]);
	await vi.advanceTimersByTimeAsync(GEO_TYPING_DELAY_MS);
	expect(lookups().filter((address) => /^e/.test(address))).toEqual(['example.org']);
	geo.reset();
});
