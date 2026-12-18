import { flushSync } from 'svelte';
import { expect, test } from 'vitest';
import type { TPROXY, TUN } from '../lib/types';
import type { Call } from '../test/settingsHarness';
import {
	alerts,
	badge,
	button,
	click,
	field,
	render,
	requested,
	resetButtons,
	settings,
	settle,
	shortcut,
	tproxyForm,
	tunForm,
	type,
	unloadArmed,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// Capture: the TUN and TPROXY forms and their explanations.

let target: HTMLElement;
let calls: Call[];
let tun: TUN;
let tproxy: TPROXY;
let fail: Map<string, string>;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get calls() {
		return calls;
	},
	set calls(value) {
		calls = value;
	},
	get tun() {
		return tun;
	},
	set tun(value) {
		tun = value;
	},
	get tproxy() {
		return tproxy;
	},
	set tproxy(value) {
		tproxy = value;
	},
	get fail() {
		return fail;
	},
	set fail(value) {
		fail = value;
	}
});

test("TUN: stored settings load into their own form, which validates the MTU and the sets, saves alone and shows the server's errors", async () => {
	tun = {
		name: 'utun9',
		addresses: ['10.99.0.1/24'],
		mtu: 1400,
		sets: { office: ['10.8.0.0/16'] }
	};
	await render('#/settings');
	expect(field('tun-name').value).toBe('utun9');
	expect(field('tun-addresses').value).toBe('10.99.0.1/24');
	expect(field('tun-mtu').value).toBe('1400');
	// Unset rules show their defaults.
	expect(field('tun-rules').value).toBe('pass->@reserved,@local,@no_proxy\ntcp\nudp');
	expect(field('tun-sets').value).toBe('office = 10.8.0.0/16');
	expect(target.querySelector<HTMLSelectElement>('#tun-strict-routes')!.value).toBe('');
	expect(badge(tunForm())).toBeNull();
	expect(tunForm().getAttribute('aria-describedby')).toBe('tun-heading-help');

	type('tun-mtu', '576');
	expect(badge(tunForm())).toBe('Unsaved changes');
	expect(badge(tproxyForm())).toBeNull();
	expect(unloadArmed()).toBe(true);
	click(button('Save & Apply', tunForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(field('tun-mtu').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('tun-mtu'));

	type('tun-mtu', '');
	type('tun-sets', 'office');
	click(button('Save & Apply', tunForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(field('tun-sets').getAttribute('aria-invalid')).toBe('true');

	type('tun-sets', 'office = 10.8.0.0/16');
	type('tun-rules', ' pass->@office \n\ntcp\nudp\n');
	(document.activeElement as HTMLElement | null)?.blur();
	await shortcut();
	expect(writes()).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/tun',
			body: {
				name: 'utun9',
				addresses: ['10.99.0.1/24'],
				rules: ['pass->@office', 'tcp', 'udp'],
				sets: { office: ['10.8.0.0/16'] }
			}
		}
	]);
	expect(badge(tunForm())).toBeNull();
	expect(unloadArmed()).toBe(false);

	// The rules differ from the defaults; resetting them brings the defaults back.
	expect(resetButtons(tunForm())).toContain('Reset Rules to its default');
	click(button('Reset Rules to its default', tunForm()));
	await settle();
	expect(field('tun-rules').value).toBe('pass->@reserved,@local,@no_proxy\ntcp\nudp');

	fail.set('PUT /apis/configs/tun', 'tun.rules: no rule captures or rejects any traffic');
	type('tun-rules', 'pass->@office');
	click(button('Save & Apply', tunForm()));
	await settle();
	expect(
		alerts().some((alert) => alert.includes('tun.rules: no rule captures or rejects any traffic'))
	).toBe(true);
	expect(badge(tunForm())).toBe('Unsaved changes');
});

test('TPROXY: stored settings load into their own form, which validates the sets and saves alone', async () => {
	tproxy = { backend: 'pf', sets: { office: ['10.8.0.0/16'] } };
	await render('#/settings');
	const backend = target.querySelector<HTMLSelectElement>('#tproxy-backend')!;
	expect(backend.value).toBe('pf');
	// Unset rules show the defaults.
	expect(field('tproxy-rules').value).toBe(
		'udp->53\ntcp->53\npass->@reserved,@local,@no_proxy\ntcp\nudp'
	);
	expect(field('tproxy-sets').value).toBe('office = 10.8.0.0/16');
	expect(badge(tproxyForm())).toBeNull();
	expect(tproxyForm().getAttribute('aria-describedby')).toBe('tproxy-heading-help');

	type('tproxy-sets', 'office');
	expect(badge(tproxyForm())).toBe('Unsaved changes');
	expect(badge(tunForm())).toBeNull();
	click(button('Save & Apply', tproxyForm()));
	await settle();
	expect(writes()).toEqual([]);
	expect(field('tproxy-sets').getAttribute('aria-invalid')).toBe('true');
	expect(document.activeElement).toBe(field('tproxy-sets'));

	type('tproxy-sets', 'office = 10.8.0.0/16, 192.0.2.10');
	type('tproxy-rules', 'udp->53\npass->@reserved,@local,@no_proxy,@office\ntcp\nudp');
	// The backend differs from this machine's, so it can be reset to it, and is then not sent.
	expect(resetButtons(tproxyForm())).toEqual([
		'Reset Backend to its default',
		'Reset Rules to its default',
		'Reset Sets to its default'
	]);
	click(button('Reset Backend to its default', tproxyForm()));
	await settle();
	expect(backend.value).toBe('iptables');
	expect(document.activeElement).toBe(backend);
	click(button('Save & Apply', tproxyForm()));
	await settle();
	const saved = {
		rules: ['udp->53', 'pass->@reserved,@local,@no_proxy,@office', 'tcp', 'udp'],
		sets: { office: ['10.8.0.0/16', '192.0.2.10'] }
	};
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/tproxy', body: saved }]);
	expect(tproxy).toEqual(saved);
	expect(badge(tproxyForm())).toBeNull();
});

test('TUN and TPROXY: each checks the behaviors of its own fuse in its form, where JumpWay offers it', async () => {
	tproxy = { fuse: { block: true } };
	await render('#/settings/tproxy');
	const group = (id: string) => target.querySelector<HTMLElement>('#' + id)!;
	// Each checkbox of the group as [its label, checked].
	const behaviors = (id: string) =>
		Array.from(group(id).querySelectorAll<HTMLInputElement>('input[type="checkbox"]')).map(
			(box) => [box.closest('label')!.textContent!.trim(), box.checked]
		);
	const toggle = (id: string) => click(target.querySelector('#' + id));
	// A group named Fuse, with a checkbox per behavior.
	for (const id of ['tun-fuse', 'tproxy-fuse']) {
		expect(group(id).getAttribute('role')).toBe('group');
		const name = document.getElementById(group(id).getAttribute('aria-labelledby')!);
		expect(name?.textContent?.trim()).toBe('Fuse');
	}
	expect(behaviors('tun-fuse')).toEqual([['Block traffic', false]]);
	expect(behaviors('tproxy-fuse')).toEqual([['Block traffic', true]]);
	// None checked is the default: TPROXY's can be reset to it.
	expect(resetButtons(tproxyForm())).toEqual(['Reset Fuse to its default']);
	expect(resetButtons(tunForm())).toEqual([]);

	// The reset unchecks every behavior, and the focus moves to the first.
	click(button('Reset Fuse to its default', tproxyForm()));
	await settle();
	expect(behaviors('tproxy-fuse')).toEqual([['Block traffic', false]]);
	expect(document.activeElement).toBe(target.querySelector('#tproxy-fuse-block'));
	click(button('Save & Apply', tproxyForm()));
	await settle();
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/tproxy', body: {} }]);
	expect(tproxy).toEqual({});

	toggle('tun-fuse-block');
	expect(behaviors('tun-fuse')).toEqual([['Block traffic', true]]);
	expect(badge(tunForm())).toBe('Unsaved changes');
	expect(badge(tproxyForm())).toBeNull();
	click(button('Save & Apply', tunForm()));
	await settle();
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/tun',
		body: { fuse: { block: true } }
	});
	expect(tun).toEqual({ fuse: { block: true } });

	// Unchecked again, it saves none.
	toggle('tun-fuse-block');
	click(button('Save & Apply', tunForm()));
	await settle();
	expect(writes().at(-1)).toEqual({ method: 'PUT', url: '/apis/configs/tun', body: {} });
	expect(tun).toEqual({});
});

test('TUN and TPROXY: no fuse where JumpWay does not offer it, and a stored one is kept', async () => {
	settings.fuse = { block: { supported: false } };
	tun = { fuse: { block: true }, mtu: 1400 };
	await render('#/settings');
	expect(target.querySelector('#tun-fuse')).toBeNull();
	expect(target.querySelector('#tproxy-fuse')).toBeNull();
	type('tun-mtu', '1420');
	click(button('Save & Apply', tunForm()));
	await settle();
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/tun', body: { mtu: 1420, fuse: { block: true } } }
	]);
});

test('TUN and TPROXY: the generated routes and system rules of the draft are explained without saving it, and marked stale once it changes', async () => {
	await render('#/settings');
	const tunSection = target.querySelector<HTMLElement>('[data-explain="tun-explain"]')!;
	type('tun-rules', 'pass->10.0.0.0/8\ntcp');
	click(button('Explain', tunSection));
	await settle();
	const tunExplain = calls.filter((call) => call.url === '/apis/configs/tun/explain');
	expect(tunExplain).toEqual([
		{
			method: 'POST',
			url: '/apis/configs/tun/explain',
			body: { rules: ['pass->10.0.0.0/8', 'tcp'] }
		}
	]);
	expect(requested('PUT /apis/configs/tun')).toBe(0);
	expect(tunSection.querySelector('h4')!.textContent).toContain('2 routes');
	expect(tunSection.querySelector('[data-explain-routes]')!.textContent).toBe(
		'0.0.0.0/1\n128.0.0.0/1'
	);
	const rows = [...tunSection.querySelectorAll('[data-process-rule]')].map((row) =>
		[...row.querySelectorAll('td')]
			.map((cell) => cell.textContent!.replace(/\s+/g, ' ').trim())
			.join(' | ')
	);
	expect(rows).toEqual([
		'1 | pass->10.0.0.0/8 | Direct | TCP and UDP',
		'2 | tcp | Through the way | TCP and UDP',
		'– | Anything else | Direct | No rule matches'
	]);
	expect(tunSection.querySelector('[data-explain-stale]')).toBeNull();
	type('tun-rules', 'udp');
	expect(tunSection.querySelector('[data-explain-stale]')).not.toBeNull();
	click(button('Explain again', tunSection));
	await settle();
	expect(tunSection.querySelector('[data-explain-stale]')).toBeNull();

	// A draft that does not read is marked as a save would mark it, and nothing is asked.
	type('tun-sets', 'office');
	click(button('Explain again', tunSection));
	await settle();
	expect(calls.filter((call) => call.url === '/apis/configs/tun/explain')).toHaveLength(2);
	expect(field('tun-sets').getAttribute('aria-invalid')).toBe('true');

	// The server's refusal shows in place of the explanation.
	type('tun-sets', '');
	fail.set('POST /apis/configs/tun/explain', 'tun.rules: no rule captures or rejects any traffic');
	click(button('Explain again', tunSection));
	await settle();
	expect(tunSection.querySelector('[role="alert"]')!.textContent).toContain(
		'no rule captures or rejects any traffic'
	);
	expect(tunSection.querySelector('[data-explain-routes]')).toBeNull();

	const tproxySection = target.querySelector<HTMLElement>('[data-explain="tproxy-explain"]')!;
	click(button('Explain', tproxySection));
	await settle();
	expect(tproxySection.textContent).toContain('Backend: iptables');
	expect(tproxySection.textContent).toContain('Families: IPv4, IPv6');
	// Both families are told once: a socket or rule of one family alone is marked with it.
	expect(tproxySection.querySelector('[data-explain-sockets]')!.textContent).toContain(
		'udp socket of the datagrams to port 53 on port 65002 IPv4 only'
	);
	// Each rule once, the packet filter's step beside JumpWay's; here JumpWay decides none.
	const ruleRows = [...tproxySection.querySelectorAll('[data-explain-rule]')].map((row) =>
		[...row.querySelectorAll('td')]
			.map((cell) => cell.textContent!.replace(/\s+/g, ' ').trim())
			.join(' | ')
	);
	expect(ruleRows).toEqual([
		'1 | udp->53 | UDP To JumpWay :65002 IPv4 only | – | Ports 53',
		'2 | pass->@office | TCP UDP Direct | – | To @office 1 narrower networks are passed by JumpWay, not the packet filter 10.1.2.3/32',
		'3 | tcp | TCP To JumpWay :65001 | – | ',
		'– | Anything else | Direct | – | No rule matches'
	]);
	// Each value in its usual form: networks are TCP/UDP chips, a set names its networks on hover,
	// and an address or network carries its address's tag.
	const office = tproxySection.querySelectorAll('[data-explain-rule]')[1];
	expect(
		[...office.querySelectorAll('[data-network]')].map((badge) =>
			badge.getAttribute('data-network')
		)
	).toEqual(['tcp', 'udp']);
	const set = office.querySelector<HTMLElement>('[data-match-set="office"]')!;
	set.dispatchEvent(new Event('pointerenter'));
	flushSync();
	expect(target.querySelector('#tooltip')?.textContent).toBe('10.0.0.0/8');
	set.dispatchEvent(new Event('pointerleave'));
	const narrow = office.querySelector<HTMLElement>('[data-match-value="10.1.2.3/32"]')!;
	expect(narrow.textContent).toBe('10.1.2.3/32');
	expect(narrow.parentElement!.querySelector('button')?.getAttribute('aria-haspopup')).toBe(
		'dialog'
	);
	expect(
		[...tproxySection.querySelectorAll('[data-system-sets] [data-set-family]')].map((line) =>
			line.textContent!.replace(/\s+/g, ' ').trim()
		)
	).toEqual(['IPv4 10.0.0.0/8', 'IPv6 none']);
	expect(tproxySection.querySelectorAll('[data-explain-process]')).toHaveLength(0);
	expect(tproxySection.querySelector('[data-process-none]')!.textContent).toContain('None');
	// The commands are folded, one family at a time, the parts every family runs alike marked so.
	const commands = tproxySection.querySelector<HTMLDetailsElement>('[data-explain-commands]')!;
	expect(commands.open).toBe(false);
	expect(
		[...commands.querySelectorAll('[data-explain-system]')].map((part) => part.textContent)
	).toEqual(['flush ruleset\n', '-A PREROUTING -j TPROXY\n']);
	expect(commands.querySelectorAll('[data-part-shared]')).toHaveLength(1);
	click(button('IPv6', commands));
	await settle();
	expect(commands.querySelector('[data-explain-family]')!.getAttribute('data-explain-family')).toBe(
		'IPv6'
	);
	expect(
		[...commands.querySelectorAll('[data-explain-system]')].map((part) => part.textContent)
	).toEqual(['flush ruleset\n', '-A PREROUTING -j TPROXY6\n']);
	expect(requested('PUT /apis/configs/tproxy')).toBe(0);
});
