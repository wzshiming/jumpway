import { changedFields, type Changed } from './changedFields';
import { readLines } from './fields';
import type { MessageKey } from './i18n.svelte';
import { list } from './list';
import type { FakeIP } from './types';

// The fake IP settings as the Settings page edits them, the fake addresses the TUN and TPROXY entries answer with: the
// unset lists filled with their defaults, the fake ranges and the fake filter edited one per line.
export interface FakeIPDraft {
	// 'on' answers the A and AAAA queries the entries capture with fake addresses, see FakeIP.
	enabled: '' | 'on';
	ranges: string;
	filter: string;
}

export interface FakeIPErrors {
	fakeRanges?: MessageKey;
	fakeFilter?: MessageKey;
}

type FakeIPReadResult = { ok: true; fakeIP: FakeIP } | { ok: false; errors: FakeIPErrors };

// A list of the stored fake_ip, or else that of the defaults.
const stored = (value: string[] | null | undefined, fallback: string[] | null | undefined) =>
	list(value).length ? list(value) : list(fallback);

// A list left empty stands for its default.
const orDefault = (values: string[], fallback: string[] | null | undefined) =>
	values.length ? values : list(fallback);

export const fakeIPDraftFrom = (
	fake: FakeIP | null | undefined,
	defaults: FakeIP = {}
): FakeIPDraft => ({
	enabled: fake?.enabled ? 'on' : '',
	ranges: stored(fake?.ranges, defaults.ranges).join('\n'),
	filter: stored(fake?.filter, defaults.filter).join('\n')
});

// An empty list is its default.
const normal = (draft: FakeIPDraft, defaults: FakeIP) => ({
	enabled: draft.enabled === 'on',
	ranges: orDefault(readLines(draft.ranges), defaults.ranges),
	filter: orDefault(readLines(draft.filter), defaults.filter)
});

export const fakeIPChanged = (draft: FakeIPDraft, defaults: FakeIP = {}): Changed<FakeIPDraft> =>
	changedFields<FakeIPDraft>(
		normal(draft, defaults),
		normal(fakeIPDraftFrom(null, defaults), defaults)
	);

// isFakeRange tells a network as the Go config takes it for fake_ip.ranges, as far as its form goes: an IPv4 or IPv6
// address and its prefix length. The server checks the rest: that it is a network, its size and what it overlaps.
export function isFakeRange(value: string): boolean {
	const at = value.indexOf('/');
	if (at < 0 || !/^\d{1,3}$/.test(value.slice(at + 1))) return false;
	const address = value.slice(0, at);
	const bits = Number(value.slice(at + 1));
	if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(address))
		return bits <= 32 && address.split('.').every((part) => Number(part) <= 255);
	return /^[0-9a-fA-F:]*:[0-9a-fA-F:]*$/.test(address) && bits <= 128;
}

// The family of a range isFakeRange accepts.
const familyOf = (range: string) => (range.includes(':') ? 6 : 4);

// isFakeFilterDomain tells a domain of fake_ip.filter as far as its form goes: a domain of the rules, with * for any
// characters. The server checks the rest.
export const isFakeFilterDomain = (value: string): boolean => !/[\s,/:@?#[\]]/.test(value);

// The fake_ip of a draft whose lists read. The ranges and the filter are kept while fake IP is off, for it to be turned
// on again as it was; a list is saved only once it differs from its default.
export function readFakeIP(draft: FakeIPDraft, defaults: FakeIP = {}): FakeIPReadResult {
	const errors: FakeIPErrors = {};
	const ranges = readLines(draft.ranges);
	if (!ranges.every(isFakeRange)) errors.fakeRanges = 'fakeRangesInvalid';
	else if (new Set(ranges.map(familyOf)).size !== ranges.length)
		errors.fakeRanges = 'fakeRangesFamily';
	if (!readLines(draft.filter).every(isFakeFilterDomain)) errors.fakeFilter = 'fakeFilterInvalid';
	if (Object.keys(errors).length) return { ok: false, errors };
	const changed = fakeIPChanged(draft, defaults);
	const fields = normal(draft, defaults);
	const fakeIP: FakeIP = {};
	if (fields.enabled) fakeIP.enabled = true;
	if (changed.ranges && fields.ranges.length) fakeIP.ranges = fields.ranges;
	if (changed.filter && fields.filter.length) fakeIP.filter = fields.filter;
	return { ok: true, fakeIP };
}

export const fakeIPSnapshot = (draft: FakeIPDraft, defaults: FakeIP = {}): string =>
	JSON.stringify(normal(draft, defaults));
