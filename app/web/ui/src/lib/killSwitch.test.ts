import { afterEach, expect, test } from 'vitest';
import { i18n } from './i18n.svelte';
import {
	killSwitchError,
	killSwitchLabel,
	killSwitchState,
	offeredKillSwitch
} from './killSwitch.svelte';
import type { Status } from './types';

// How the kill switch reads, as the tray labels it.

afterEach(() => i18n.dispose());

test('the kill switch is off, on, blocking, or failed with why', () => {
	expect(killSwitchState({ supported: true, enabled: false })).toBe('off');
	expect(killSwitchState({ supported: true, enabled: true })).toBe('on');
	expect(killSwitchState({ supported: true, enabled: true, blocking: true })).toBe('blocking');
	expect(killSwitchState({ supported: true, enabled: true, error: 'denied' })).toBe('failed');
	// What the config turns off neither blocks nor fails.
	expect(killSwitchState({ supported: true, enabled: false, error: 'denied' })).toBe('off');

	expect(killSwitchLabel({ supported: true, enabled: false })).toBe('Off');
	expect(killSwitchLabel({ supported: true, enabled: true })).toBe('On');
	expect(killSwitchLabel({ supported: true, enabled: true, blocking: true })).toBe('Blocking');
	expect(killSwitchLabel({ supported: true, enabled: true, error: 'denied' })).toBe('Cannot block');

	// Why it cannot block, its proxy credentials masked; nothing while it can.
	const failed = { supported: true, enabled: true, error: 'http://u:secret@proxy:8080 denied' };
	expect(killSwitchError(failed)).toContain('denied');
	expect(killSwitchError(failed)).not.toContain('secret');
	expect(killSwitchError({ supported: true, enabled: true, blocking: true })).toBe('');
	expect(killSwitchError({ supported: true, enabled: false, error: 'denied' })).toBe('');
	i18n.setLanguage('zh');
	expect(killSwitchLabel({ supported: true, enabled: true, blocking: true })).toBe(
		'\u6b63\u5728\u963b\u65ad'
	);
});

test('only a kill switch JumpWay offers here is shown', () => {
	const status = (kill?: Status['kill_switch']): Status => ({
		address: '',
		running: true,
		rules: [],
		kill_switch: kill
	});
	expect(offeredKillSwitch(status({ supported: true, enabled: true }))).toEqual({
		supported: true,
		enabled: true
	});
	expect(offeredKillSwitch(status({ supported: false, enabled: false }))).toBeNull();
	expect(offeredKillSwitch(status())).toBeNull();
	expect(offeredKillSwitch(null)).toBeNull();
});
