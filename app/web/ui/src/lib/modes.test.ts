import { afterEach, expect, test } from 'vitest';
import { i18n } from './i18n.svelte';
import { modeLabel, modeRun, offeredModes } from './modes.svelte';
import type { Mode, RuleStatus, Status } from './types';

// How the proxy modes read, as the tray labels them.

afterEach(() => i18n.dispose());

const rules: RuleStatus[] = [
	{ name: 'office', address: '127.0.0.1:1097', remote: false, running: true, tun: 'utun5' },
	{ name: 'lab', address: '127.0.0.1:1098', remote: false, running: false, error: 'TUN denied' },
	{ name: 'home', address: '127.0.0.1:1099', remote: false, running: true, tproxy: 'nftables' },
	{
		name: 'both',
		address: '127.0.0.1:1100',
		remote: false,
		running: true,
		tun: 'utun6',
		tproxy: 'pf'
	},
	{ name: 'idle', address: '127.0.0.1:1101', remote: false, running: true }
];
const on = (rule: string): Mode => ({ supported: true, rule, rules: [rule] });
const off: Mode = { supported: true, rules: [] };

test('a mode runs off, on with what it runs on, starting, or failed with why', () => {
	expect(modeRun('transparent-proxy', off, rules)).toEqual({ state: 'off', rule: '', detail: '' });
	expect(modeRun('system-proxy', on('office'), rules)).toEqual({
		state: 'on',
		rule: 'office',
		detail: '127.0.0.1:1097'
	});
	expect(modeRun('transparent-proxy', on('office'), rules)).toEqual({
		state: 'on',
		rule: 'office',
		detail: 'utun5'
	});
	expect(modeRun('transparent-proxy', on('home'), rules).detail).toBe('nftables');
	// Both entries up: what each runs on.
	expect(modeRun('transparent-proxy', on('both'), rules).detail).toBe('utun6 + pf');
	expect(modeRun('transparent-proxy', on('lab'), rules)).toEqual({
		state: 'failed',
		rule: 'lab',
		detail: 'TUN denied'
	});
});

test('a mode is labelled as the tray labels it', () => {
	expect(modeLabel('transparent-proxy', off, rules)).toBe('Off');
	expect(modeLabel('transparent-proxy', on('office'), rules)).toBe('office (utun5)');
	expect(modeLabel('transparent-proxy', on('lab'), rules)).toBe('lab');
	// Not up yet: the rule alone.
	expect(modeLabel('transparent-proxy', on('idle'), rules)).toBe('idle');
	// The system proxy's address is not part of its label.
	expect(modeLabel('system-proxy', on('office'), rules)).toBe('office');
	i18n.setLanguage('zh');
	expect(modeLabel('transparent-proxy', off, rules)).toBe('\u5173\u95ed');
});

test('only the modes JumpWay offers here are shown, in the order of the tray', () => {
	const status = {
		address: '',
		running: true,
		rules: [],
		modes: { system_proxy: { ...off, supported: false }, transparent_proxy: on('home') }
	} satisfies Status;
	expect(offeredModes(status).map((entry) => entry.name)).toEqual(['transparent-proxy']);
	expect(offeredModes({ address: '', running: true, rules: [] })).toEqual([]);
	expect(offeredModes(null)).toEqual([]);
});
