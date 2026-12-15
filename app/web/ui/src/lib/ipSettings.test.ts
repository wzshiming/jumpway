import { describe, expect, test } from 'vitest';
import { ipChanged, ipDraftFrom, ipSnapshot, readIP } from './ipSettings';
import type { IP } from './types';

describe('global IP settings', () => {
	test('every stored setting reads back unchanged', () => {
		for (const ip of [{}, { disable_ipv4: true }, { disable_ipv6: true }] as IP[]) {
			expect(readIP(ipDraftFrom(ip)), JSON.stringify(ip)).toEqual(ip);
		}
	});

	test('nothing stored keeps both families and saves an empty object', () => {
		for (const stored of [null, undefined, {}]) {
			const draft = ipDraftFrom(stored);
			expect(draft).toEqual({ family: '' });
			expect(ipChanged(draft).family).toBe(false);
			expect(readIP(draft)).toEqual({});
		}
	});

	test('the family keeps one IP family by disabling the other', () => {
		const draft = ipDraftFrom({});
		draft.family = 'ipv4';
		expect(ipChanged(draft).family).toBe(true);
		expect(readIP(draft)).toEqual({ disable_ipv6: true });
		draft.family = 'ipv6';
		expect(readIP(draft)).toEqual({ disable_ipv4: true });
		draft.family = '';
		expect(readIP(draft)).toEqual({});
	});

	test('stored flags draft as the family they keep; both or neither keep both', () => {
		expect(ipDraftFrom({ disable_ipv6: true }).family).toBe('ipv4');
		expect(ipDraftFrom({ disable_ipv4: true }).family).toBe('ipv6');
		expect(ipDraftFrom({ disable_ipv4: false, disable_ipv6: false }).family).toBe('');
		expect(ipDraftFrom({ disable_ipv4: true, disable_ipv6: true }).family).toBe('');
	});

	test('the snapshot changes with the family and returns when it is undone', () => {
		const draft = ipDraftFrom({ disable_ipv6: true });
		const before = ipSnapshot(draft);
		draft.family = 'ipv6';
		expect(ipSnapshot(draft)).not.toBe(before);
		draft.family = 'ipv4';
		expect(ipSnapshot(draft)).toBe(before);
	});
});
