import { afterEach, expect, test } from 'vitest';
import { i18n } from './i18n.svelte';
import { activeFuse, fuseError, fuseLabel, fuseOffered, fuseState } from './fuse';
import type { Fuse, Mode, Status } from './types';

// How the fuse of the TUN or TPROXY entry that is on reads.

afterEach(() => i18n.dispose());

test('the fuse stands by, blocks, or cannot block with why', () => {
	expect(fuseState({ supported: true })).toBe('on');
	expect(fuseState({ supported: true, blocking: true })).toBe('blocking');
	expect(fuseState({ supported: true, error: 'denied' })).toBe('failed');

	expect(fuseLabel({ supported: true })).toBe('On');
	expect(fuseLabel({ supported: true, blocking: true })).toBe('Blocking');
	expect(fuseLabel({ supported: true, error: 'denied' })).toBe('Cannot block');

	// Why it cannot block, its proxy credentials masked; nothing while it can.
	const failed = { supported: true, error: 'http://u:secret@proxy:8080 denied' };
	expect(fuseError(failed)).toContain('denied');
	expect(fuseError(failed)).not.toContain('secret');
	expect(fuseError({ supported: true, blocking: true })).toBe('');
	i18n.setLanguage('zh');
	expect(fuseLabel({ supported: true, blocking: true })).toBe('\u6b63\u5728\u963b\u65ad');
});

test('the fuse shows for the entry that is on, while its settings turn it on', () => {
	const mode = (rule: string, blown = false): Mode => ({
		supported: true,
		rule: rule || undefined,
		rules: ['office'],
		fuse: blown || undefined
	});
	const status = (tun: Mode, tproxy: Mode, blown: Fuse | undefined): Status => ({
		address: '',
		running: true,
		rules: [],
		modes: { system_proxy: mode(''), tun, tproxy },
		fuse: blown
	});
	const blown = { supported: true, blocking: true };
	expect(activeFuse(status(mode(''), mode('office', true), blown))).toEqual(blown);
	expect(activeFuse(status(mode('office', true), mode(''), blown))).toEqual(blown);
	// That of the entry that is off does nothing.
	expect(activeFuse(status(mode('office'), mode('', true), blown))).toBeNull();
	expect(activeFuse(status(mode(''), mode('', true), blown))).toBeNull();
	// Nor where JumpWay does not offer it, or does not tell it.
	expect(activeFuse(status(mode('', true), mode('office', true), { supported: false }))).toBeNull();
	expect(activeFuse(status(mode(''), mode('office', true), undefined))).toBeNull();
	expect(activeFuse(null)).toBeNull();

	expect(fuseOffered(status(mode(''), mode(''), { supported: true }))).toBe(true);
	expect(fuseOffered(status(mode(''), mode(''), { supported: false }))).toBe(false);
	expect(fuseOffered(null)).toBe(false);
});
