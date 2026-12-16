import { unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import type { Address, Rule } from '../lib/types';
import {
	freshApi,
	mountApp,
	resetApp,
	stubFetch,
	type ApiState,
	type Call,
	type MountedApp
} from '../test/rulesHarness';

// The overview rule list, read through the whole app mounted in jsdom against
// a method-aware in-memory /apis stub (src/test/rulesHarness.ts).

let target: HTMLElement;
let app: MountedApp | null = null;
let rules: Rule[];
let webUI: Address;
let calls: Call[];
let fail: ApiState['fail'];
let delay: ApiState['delay'];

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

test('the overview lists every rule with its management facts: state, mode and its route from entry through each chain to the target; disabled ones too', async () => {
	await render('#/');
	expect(target.querySelector('h1')?.textContent).toBe('Rules');
	const cards = Array.from(target.querySelectorAll('main article'));
	expect(cards.map((card) => card.querySelector('header a')?.textContent?.trim())).toEqual([
		'office',
		'mirror',
		'db-tunnel',
		'lab'
	]);
	const facts = (card: Element) => ({
		state: card.querySelector('[data-state]')?.textContent?.trim(),
		mode: card.querySelector('header p')?.textContent?.replace(/\s+/g, ' ').trim(),
		route: Array.from(card.querySelectorAll<HTMLElement>('[data-route] > li')).map(
			(step) =>
				(step.dataset.routeNode ?? step.dataset.routeSegment) +
				': ' +
				step.textContent!.replace(/\s+/g, ' ').trim()
		)
	});
	// The exit chain reads in the order connections pass it: hop 2 (dialed first), then the exit node.
	expect(facts(cards[0])).toEqual({
		state: 'Running',
		mode: 'Proxy',
		route: [
			'entry: Listens on this machine 127.0.0.1:18097',
			'forward: Exit chain \u00b7 2 hops bastion.example ssh +1 hop-a.example socks5',
			'target: Target chosen by each client any host:port'
		]
	});
	// A remote entry is bound on the listen chain's first hop and carried back to this machine.
	expect(facts(cards[2])).toEqual({
		state: 'Retrying (3)',
		mode: 'Port forward',
		route: [
			'entry: Listens on edge.example 0.0.0.0:18099',
			'listen: Listen chain \u00b7 1 hop edge.example ssh',
			'local: This machine',
			'forward: Exit chain \u00b7 direct',
			'target: Target 127.0.0.1:5432'
		]
	});
	expect(facts(cards[3])).toEqual({
		state: 'Disabled',
		mode: 'Proxy',
		route: [
			'entry: Listens on this machine 127.0.0.1:18100',
			'forward: Exit chain \u00b7 direct',
			'target: Target chosen by each client any host:port'
		]
	});
	expect(cards[0].querySelector('a[href="#/rules/office"]')).not.toBeNull();
	expect(cards[0].querySelector('a[href="#/stats?rule=office"]')).not.toBeNull();
	expect(
		target.querySelector('main section[aria-label="Rules"] a[href="#/new"]')?.textContent?.trim()
	).toBe('New rule');
});
