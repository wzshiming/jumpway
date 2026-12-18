import { flushSync, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import type { Address, DNS, Rule } from '../lib/types';
import {
	callLog,
	freshApi,
	mountApp,
	resetApp,
	rulesDom,
	save,
	stubFetch,
	type ApiState,
	type Call,
	type MountedApp
} from '../test/rulesHarness';

// The DNS of a rule, chosen in its exit chain: none, the default one or another by name.

let target: HTMLElement;
let app: MountedApp | null = null;
let rules: Rule[];
let webUI: Address;
let calls: Call[];
let fail: ApiState['fail'];
let delay: ApiState['delay'];
let dns: DNS;

const { writes } = callLog(() => calls);
const { type } = rulesDom(() => target);

beforeEach(() => {
	vi.useFakeTimers();
	({ rules, webUI, calls, fail, delay } = freshApi());
	dns = {
		groups: [
			{ name: 'main', default: true, servers: ['1.1.1.1'] },
			{ name: 'remote', servers: ['tls://dns.google'] },
			{ name: 'local', servers: ['192.168.1.1'], direct: true }
		]
	};
	stubFetch(() => ({ rules, webUI, calls, fail, delay, dns }));
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	resetApp();
});

const select = () => target.querySelector<HTMLSelectElement>('#exit-dns')!;
const options = () => Array.from(select().options).map((option) => option.value);
const labels = () => Array.from(select().options).map((option) => option.textContent?.trim());

test('the exit chain offers each DNS with servers, and the one chosen is saved with the forward', async () => {
	({ target, app } = await mountApp('#/rules/office'));
	expect(options()).toEqual(['', 'main', 'remote', 'local']);
	expect(labels()).toEqual(['None: the proxies resolve domains', 'main', 'remote', 'local']);
	expect(select().value).toBe('');
	select().value = 'local';
	select().dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
	await save();
	const [write] = writes();
	expect(write.url).toBe('/apis/configs/rules/office');
	expect((write.body as Rule).forward.dns).toBe('local');
});

test('a group the rule names stays when another field is saved, even one the config no longer has', async () => {
	rules = rules.map((rule) =>
		rule.name === 'office' ? { ...rule, forward: { ...rule.forward, dns: 'gone' } } : rule
	);
	({ target, app } = await mountApp('#/rules/office'));
	expect(options()).toEqual(['', 'gone', 'main', 'remote', 'local']);
	expect(select().value).toBe('gone');
	type('listen-port', '18190');
	await save();
	const [write] = writes();
	expect((write.body as Rule).forward.dns).toBe('gone');
	expect((write.body as Rule).listen.port).toBe(18190);
});

test('a DNS without servers is no choice: a rule names one only with servers to ask', async () => {
	dns = {
		groups: [
			{ name: 'captured', default: true, servers: [] },
			{ name: 'remote', servers: ['tls://dns.google'] }
		]
	};
	({ target, app } = await mountApp('#/rules/office'));
	expect(options()).toEqual(['', 'remote']);
	expect(target.querySelector('[data-dns-empty]')).toBeNull();
});

test('without any DNS to choose, the exit chain links to the DNS settings', async () => {
	dns = {};
	({ target, app } = await mountApp('#/rules/office'));
	expect(options()).toEqual(['']);
	expect(target.querySelector('[data-dns-empty] a')?.getAttribute('href')).toBe('#/settings/dns');
});
