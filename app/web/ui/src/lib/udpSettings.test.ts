import { describe, expect, test } from 'vitest';
import {
	readUDP,
	udpChanged,
	udpDraftFrom,
	udpSnapshot,
	type UDPDraft,
	type UDPErrors
} from './udpSettings';
import type { UDP } from './types';

const saved = (draft: UDPDraft): UDP => {
	const result = readUDP(draft);
	if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
	return result.udp;
};
const errorsOf = (draft: UDPDraft): UDPErrors => {
	const result = readUDP(draft);
	return result.ok ? {} : result.errors;
};

describe('global UDP settings', () => {
	test('every stored setting reads back unchanged', () => {
		for (const udp of [
			{},
			{ mode: 'proxy' },
			{ mode: 'direct', nat: 'symmetric', idle: 120 },
			{ mode: 'block', nat: 'full-cone' },
			{ idle: 1 }
		] as UDP[]) {
			expect(saved(udpDraftFrom(udp)), JSON.stringify(udp)).toEqual(udp);
		}
	});

	test('nothing stored drafts empty fields and saves an empty object', () => {
		for (const stored of [null, undefined, {}]) {
			const draft = udpDraftFrom(stored);
			expect(draft).toEqual({ mode: '', nat: '', idle: '' });
			expect(saved(draft)).toEqual({});
		}
	});

	test('a stored zero idle drafts as empty and is not sent', () => {
		const draft = udpDraftFrom({ idle: 0 });
		expect(draft.idle).toBe('');
		expect(saved(draft)).toEqual({});
	});

	test('clearing a setting removes its key', () => {
		const draft = udpDraftFrom({ mode: 'direct', idle: 120 });
		draft.mode = '';
		expect(saved(draft)).toEqual({ idle: 120 });
		draft.idle = ' ';
		expect(saved(draft)).toEqual({});
	});

	test('typed values are trimmed and the idle sent as a number', () => {
		expect(saved({ mode: 'block', nat: 'full-cone', idle: ' 90 ' })).toEqual({
			mode: 'block',
			nat: 'full-cone',
			idle: 90
		});
	});

	test('the idle must be a whole number of seconds from 0 to 4294967295', () => {
		const check = (idle: string) => errorsOf({ mode: '', nat: '', idle });
		for (const idle of ['', ' ', '0', '1', '60', '86400', '4294967295']) {
			expect(check(idle), idle).toEqual({});
		}
		for (const idle of ['-1', '1.5', '1e3', 'x', '+5', '0x10', '4294967296', '9007199254740993']) {
			expect(check(idle), idle).toEqual({ udpIdle: 'idleInvalid' });
		}
	});

	test('snapshot tracks every setting, so editing one is dirty and undoing it is clean', () => {
		const stored: UDP = { mode: 'direct' };
		const before = udpSnapshot(udpDraftFrom(stored));
		const edits: ((draft: UDPDraft) => void)[] = [
			(draft) => (draft.mode = 'block'),
			(draft) => (draft.nat = 'symmetric'),
			(draft) => (draft.idle = '30')
		];
		for (const edit of edits) {
			const draft = udpDraftFrom(stored);
			edit(draft);
			expect(udpSnapshot(draft), edit.toString()).not.toBe(before);
		}
		const undone = udpDraftFrom(stored);
		undone.mode = 'block';
		undone.mode = 'direct';
		expect(udpSnapshot(undone)).toBe(before);
	});
});

describe('UDP defaults', () => {
	test('an unset idle shows the default, unchanged and not saved; mode and nat keep their own default choice', () => {
		const defaults: UDP = { idle: 60 };
		const draft = udpDraftFrom({}, defaults);
		expect(draft).toEqual({ mode: '', nat: '', idle: '60' });
		expect(udpChanged(draft, defaults)).toEqual({ mode: false, nat: false, idle: false });
		expect(readUDP(draft, defaults)).toEqual({ ok: true, udp: {} });
		const changed = { ...draft, idle: '120', mode: 'direct' as const };
		expect(udpChanged(changed, defaults)).toEqual({ mode: true, nat: false, idle: true });
		expect(readUDP(changed, defaults)).toEqual({ ok: true, udp: { mode: 'direct', idle: 120 } });
		expect(udpChanged({ ...draft, idle: '' }, defaults).idle).toBe(false);
	});
});
