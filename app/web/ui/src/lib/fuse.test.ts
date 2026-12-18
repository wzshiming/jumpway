import { afterEach, expect, test } from 'vitest';
import { i18n } from './i18n.svelte';
import {
	activeFuseBlock,
	fuseBlockError,
	fuseBlockLabel,
	fuseBlockState,
	fuseOffered
} from './fuse';
import type { FuseBlock, Mode, Status } from './types';

// How the block of the fuse of the TUN or TPROXY entry that is on reads.

afterEach(() => i18n.dispose());

test('the block stands by, blocks, or cannot block with why', () => {
	expect(fuseBlockState({ supported: true })).toBe('on');
	expect(fuseBlockState({ supported: true, blocking: true })).toBe('blocking');
	expect(fuseBlockState({ supported: true, error: 'denied' })).toBe('failed');

	expect(fuseBlockLabel({ supported: true })).toBe('On');
	expect(fuseBlockLabel({ supported: true, blocking: true })).toBe('Blocking');
	expect(fuseBlockLabel({ supported: true, error: 'denied' })).toBe('Cannot block');

	// Why it cannot block, its proxy credentials masked; nothing while it can.
	const failed = { supported: true, error: 'http://u:secret@proxy:8080 denied' };
	expect(fuseBlockError(failed)).toContain('denied');
	expect(fuseBlockError(failed)).not.toContain('secret');
	expect(fuseBlockError({ supported: true, blocking: true })).toBe('');
	i18n.setLanguage('zh');
	expect(fuseBlockLabel({ supported: true, blocking: true })).toBe('\u6b63\u5728\u963b\u65ad');
});

test('the block shows for the entry that is on, while its fuse blocks', () => {
	const mode = (rule: string, block = false): Mode => ({
		supported: true,
		rule: rule || undefined,
		rules: ['office'],
		fuse: block ? { block: true } : undefined
	});
	const status = (tun: Mode, tproxy: Mode, block: FuseBlock | undefined): Status => ({
		address: '',
		running: true,
		rules: [],
		modes: { system_proxy: mode(''), tun, tproxy },
		fuse: block && { block }
	});
	const blocking = { supported: true, blocking: true };
	expect(activeFuseBlock(status(mode(''), mode('office', true), blocking))).toEqual(blocking);
	expect(activeFuseBlock(status(mode('office', true), mode(''), blocking))).toEqual(blocking);
	// That of the entry that is off does nothing, nor a fuse that does not block.
	expect(activeFuseBlock(status(mode('office'), mode('', true), blocking))).toBeNull();
	expect(activeFuseBlock(status(mode(''), mode('', true), blocking))).toBeNull();
	const empty = { ...mode('office'), fuse: {} };
	expect(activeFuseBlock(status(mode(''), empty, blocking))).toBeNull();
	// Nor where JumpWay does not offer it, or does not tell it.
	expect(
		activeFuseBlock(status(mode('', true), mode('office', true), { supported: false }))
	).toBeNull();
	expect(activeFuseBlock(status(mode(''), mode('office', true), undefined))).toBeNull();
	expect(activeFuseBlock(null)).toBeNull();

	expect(fuseOffered(status(mode(''), mode(''), { supported: true }))).toBe(true);
	expect(fuseOffered(status(mode(''), mode(''), { supported: false }))).toBe(false);
	expect(fuseOffered(null)).toBe(false);
});
