import { afterEach, expect, test } from 'vitest';
import { i18n } from './i18n.svelte';
import { modeLabel, modeRun, offeredModes } from './modes.svelte';
import type { Mode, RuleStatus, Status } from './types';

// How the proxy modes read, as the tray labels them.

afterEach(() => i18n.dispose());

const rules: RuleStatus[] = [
	{ name: 'office', address: '127.0.0.1:1097', remote: false, running: true, tun: 'utun5' },
	{ name: 'lab', address: '127.0.0.1:1098', remote: false, running: false, error: 'TUN denied' },
	{ name: 'home', address: '127.0.0.1:1099', remote: false, running: true, tproxy: 'nftables' }
];
const on = (rule: string): Mode => ({ supported: true, rule, rules: [rule] });
const off: Mode = { supported: true, rules: [] };

test('a mode runs off, on with what it runs on, starting, or failed with why', () => {
	expect(modeRun('tun', off, rules)).toEqual({ state: 'off', rule: '', detail: '' });
	expect(modeRun('system-proxy', on('office'), rules)).toEqual({
		state: 'on',
		rule: 'office',
		detail: '127.0.0.1:1097'
	});
	expect(modeRun('tun', on('office'), rules)).toEqual({
		state: 'on',
		rule: 'office',
		detail: 'utun5'
	});
	// office runs no TPROXY: it is not up yet.
	expect(modeRun('tproxy', on('office'), rules).state).toBe('starting');
	expect(modeRun('tproxy', on('home'), rules).detail).toBe('nftables');
	expect(modeRun('tun', on('lab'), rules)).toEqual({
		state: 'failed',
		rule: 'lab',
		detail: 'TUN denied'
	});
});

test('a mode is labelled as the tray labels it', () => {
	expect(modeLabel('tun', off, rules)).toBe('Off');
	expect(modeLabel('tun', on('office'), rules)).toBe('office (utun5)');
	expect(modeLabel('tun', on('lab'), rules)).toBe('lab');
	// The system proxy's address is not part of its label.
	expect(modeLabel('system-proxy', on('office'), rules)).toBe('office');
	i18n.setLanguage('zh');
	expect(modeLabel('tproxy', off, rules)).toBe('\u5173\u95ed');
});

test('only the modes JumpWay offers here are shown, in the order of the tray', () => {
	const status = {
		address: '',
		running: true,
		rules: [],
		modes: { system_proxy: off, tun: { ...off, supported: false }, tproxy: on('home') }
	} satisfies Status;
	expect(offeredModes(status).map((entry) => entry.name)).toEqual(['system-proxy', 'tproxy']);
	expect(offeredModes({ address: '', running: true, rules: [] })).toEqual([]);
	expect(offeredModes(null)).toEqual([]);
});
