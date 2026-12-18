import { describe, expect, test } from 'vitest';
import {
	fakeIPChanged,
	fakeIPDraftFrom,
	fakeIPSnapshot,
	isFakeFilterDomain,
	isFakeRange,
	readFakeIP,
	type FakeIPDraft
} from './fakeIPSettings';
import type { FakeIP } from './types';

const defaults: FakeIP = {
	ranges: ['198.19.0.0/16', 'fd00:6a77:7761:1::/64'],
	filter: ['*.lan', '*.local']
};
const saved = (draft: FakeIPDraft): FakeIP => {
	const result = readFakeIP(draft, defaults);
	if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
	return result.fakeIP;
};
const empty = () => fakeIPDraftFrom(null, defaults);

describe('fake IP', () => {
	test('nothing stored drafts it off with the default lists and saves an empty object', () => {
		for (const stored of [null, undefined, {}]) {
			const draft = fakeIPDraftFrom(stored, defaults);
			expect(draft).toEqual({
				enabled: '',
				ranges: '198.19.0.0/16\nfd00:6a77:7761:1::/64',
				filter: '*.lan\n*.local'
			});
			expect(Object.values(fakeIPChanged(draft, defaults)).some(Boolean)).toBe(false);
			expect(saved(draft)).toEqual({});
		}
	});

	test('the ranges are networks, at most one per family', () => {
		for (const range of [
			'198.19.0.0/16',
			'10.0.0.0/8',
			'fd00:6a77:7761:1::/64',
			'::/0',
			'1.2.3.4/32'
		]) {
			expect(isFakeRange(range), range).toBe(true);
		}
		for (const range of [
			'198.19.0.0',
			'198.19.0.0/33',
			'256.0.0.0/8',
			'fd00::/129',
			'x/8',
			'/8',
			'example.com/16',
			'1.2.3/24',
			'10.0.0.0/ 8'
		]) {
			expect(isFakeRange(range), range).toBe(false);
		}
		const check = (ranges: string) => {
			const result = readFakeIP({ ...empty(), ranges }, defaults);
			return result.ok ? null : (result.errors.fakeRanges ?? null);
		};
		expect(check('198.19.0.0/16\nfd00::/64')).toBeNull();
		expect(check('198.19.0.0/16\nnonsense')).toBe('fakeRangesInvalid');
		expect(check('198.19.0.0/16\n10.0.0.0/8')).toBe('fakeRangesFamily');
		expect(check('fd00::/64\nfd01::/64')).toBe('fakeRangesFamily');
	});

	test('the filter holds domains as the rules write them', () => {
		for (const domain of [
			'example.com',
			'*.example.com',
			'time.*.com',
			'localhost',
			'xn--fiqs8s.cn'
		]) {
			expect(isFakeFilterDomain(domain), domain).toBe(true);
		}
		for (const domain of ['a b', 'example.com:443', 'https://example.com', 'a,b', '1.2.3.0/24']) {
			expect(isFakeFilterDomain(domain), domain).toBe(false);
		}
		expect(readFakeIP({ ...empty(), filter: '*.corp\nexample.com:80' }, defaults)).toEqual({
			ok: false,
			errors: { fakeFilter: 'fakeFilterInvalid' }
		});
	});

	test('the default ranges and filter show unchanged and are not saved; other ones are, on or off', () => {
		const draft = fakeIPDraftFrom({ enabled: true }, defaults);
		expect(draft.enabled).toBe('on');
		const changed = fakeIPChanged(draft, defaults);
		expect([changed.enabled, changed.ranges, changed.filter]).toEqual([true, false, false]);
		expect(saved(draft)).toEqual({ enabled: true });
		// Emptied lists stand for their defaults.
		expect(saved({ ...draft, ranges: ' \n', filter: '' })).toEqual({ enabled: true });
		// Lists of its own are kept while fake IP is off, and nothing is saved once everything is back to the defaults.
		const own = { enabled: '' as const, ranges: ' 10.200.0.0/16 ', filter: '*.lan\n*.corp' };
		expect(fakeIPChanged(own, defaults).ranges).toBe(true);
		expect(saved(own)).toEqual({ ranges: ['10.200.0.0/16'], filter: ['*.lan', '*.corp'] });
		expect(saved({ ...draft, enabled: '' })).toEqual({});
	});

	test('the snapshot ignores blank lines and spaces, and an emptied list reads as its default', () => {
		const draft = fakeIPDraftFrom({ enabled: true }, defaults);
		const before = fakeIPSnapshot(draft, defaults);
		expect(fakeIPSnapshot({ ...draft, ranges: '' }, defaults)).toBe(before);
		expect(fakeIPSnapshot({ ...draft, filter: ' *.lan \n\n*.local ' }, defaults)).toBe(before);
		expect(fakeIPSnapshot({ ...draft, enabled: '' }, defaults)).not.toBe(before);
	});
});
