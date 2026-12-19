import { afterEach, beforeEach, describe, expect, test } from 'vitest';
import { geoSourcesFixture } from '../../e2e/fixtures/api';
import {
	DOWNLOAD_DEFAULT,
	DOWNLOAD_DIRECT,
	downloadChoice,
	downloadDefaultLabel,
	downloadFields,
	downloadLabel,
	downloadRuleChoices
} from './downloads';
import { i18n } from './i18n.svelte';
import {
	DEFAULT_INTERVALS,
	hostsFileOf,
	intervalChoices,
	intervalDefaultLabel,
	intervalLabel,
	LIST_INTERVALS,
	sourceDefaults,
	sourceDraftFrom,
	sourceOf
} from './listsSettings';
import { emptyDraft, readRule } from './ruleEditor';
import { defaultsDraftFrom, ipLocationDraftFrom, readDefaults, readIPLocation } from './settings';

beforeEach(() => i18n.init());
afterEach(() => {
	i18n.dispose();
	// The language a test chose is kept, as the page keeps it.
	localStorage.clear();
});

describe('the choice of a download', () => {
	test('reads back as the config held it: a rule of its own, directly, or the default', () => {
		for (const stored of [{}, { download_direct: true }, { download_rule: 'office' }]) {
			expect(downloadFields(downloadChoice(stored))).toEqual(stored);
		}
		expect(downloadChoice({})).toBe(DOWNLOAD_DEFAULT);
		expect(downloadChoice({ download_direct: true })).toBe(DOWNLOAD_DIRECT);
		expect(downloadChoice({ download_rule: 'office' })).toBe('office');
		// The server refuses both; a rule of its own is what it would go by.
		expect(downloadChoice({ download_rule: 'office', download_direct: true })).toBe('office');
		expect(downloadChoice({ download_direct: false })).toBe(DOWNLOAD_DEFAULT);
	});

	test('the choice to download directly can never be taken for a rule, whose name cannot hold "/"', () => {
		expect(DOWNLOAD_DIRECT).toContain('/');
		const draft = emptyDraft();
		draft.name = DOWNLOAD_DIRECT;
		const read = readRule(draft);
		expect(read.ok).toBe(false);
		if (!read.ok) expect(read.errors.name).toBe('ruleNameSlash');
	});

	test('offers the proxy rules, and first the rule chosen if it is none of them now', () => {
		expect(downloadRuleChoices(['office', 'home'], DOWNLOAD_DEFAULT)).toEqual(['office', 'home']);
		expect(downloadRuleChoices(['office', 'home'], DOWNLOAD_DIRECT)).toEqual(['office', 'home']);
		expect(downloadRuleChoices(['office', 'home'], 'home')).toEqual(['office', 'home']);
		expect(downloadRuleChoices(['office', 'home'], 'gone')).toEqual(['gone', 'office', 'home']);
	});

	test('the default names what it follows: the download rule of the defaults, or directly', () => {
		expect(downloadLabel('')).toBe('Directly');
		expect(downloadLabel('office')).toBe('Through rule office');
		expect(downloadDefaultLabel('')).toBe('Default (directly)');
		expect(downloadDefaultLabel('office')).toBe('Default (through rule office)');
		// A rule's name keeps its case.
		expect(downloadDefaultLabel('Office')).toBe('Default (through rule Office)');
		i18n.setLanguage('zh');
		expect(downloadLabel('')).toBe('直连');
		expect(downloadLabel('office')).toBe('经由规则 office');
		expect(downloadDefaultLabel('')).toBe('默认（直连）');
		expect(downloadDefaultLabel('office')).toBe('默认（经由规则 office）');
	});
});

describe('the downloads that choose their way', () => {
	test('the IP location databases follow the default unless they choose a rule or to download directly', () => {
		for (const stored of [{}, { download_direct: true }, { download_rule: 'office' }]) {
			expect(
				readIPLocation(ipLocationDraftFrom(stored, geoSourcesFixture), geoSourcesFixture)
			).toEqual(stored);
		}
		const draft = ipLocationDraftFrom({ download_direct: true }, geoSourcesFixture);
		expect(draft.download).toBe(DOWNLOAD_DIRECT);
		draft.download = 'office';
		expect(readIPLocation(draft, geoSourcesFixture)).toEqual({ download_rule: 'office' });
		draft.download = DOWNLOAD_DEFAULT;
		expect(readIPLocation(draft, geoSourcesFixture)).toEqual({});
	});

	test('a URL of a list or a hosts file chooses its way; a file is not downloaded and chooses none', () => {
		const url = sourceDraftFrom({ url: 'https://lists.example/ads.txt', download_direct: true });
		expect(url.download).toBe(DOWNLOAD_DIRECT);
		expect(sourceOf(url, null)).toEqual({
			url: 'https://lists.example/ads.txt',
			download_direct: true
		});
		expect(hostsFileOf(url)).toEqual({
			url: 'https://lists.example/ads.txt',
			download_direct: true
		});
		url.kind = 'file';
		url.file = './ads.txt';
		expect(sourceOf(url, null)).toEqual({ file: './ads.txt' });
		expect(hostsFileOf(url)).toEqual({ file: './ads.txt' });
		url.kind = 'url';
		url.download = DOWNLOAD_DEFAULT;
		expect(hostsFileOf(url)).toEqual({ url: 'https://lists.example/ads.txt' });
	});
});

describe('the update interval of a URL', () => {
	test('a URL follows the defaults unless it sets its own, which is saved as chosen', () => {
		const url = sourceDraftFrom({ url: 'https://lists.example/ads.txt' });
		// Left on the default, nothing is written: the source keeps following the defaults.
		expect(url.interval).toBe('');
		expect(sourceOf(url, null)).toEqual({ url: 'https://lists.example/ads.txt' });
		expect(hostsFileOf(url)).toEqual({ url: 'https://lists.example/ads.txt' });
		for (const interval of ['24h', '12h', '90m']) {
			const own = sourceDraftFrom({
				url: 'https://lists.example/ads.txt',
				update_interval: interval
			});
			expect(own.interval).toBe(interval);
			expect(sourceOf(own, null).update_interval).toBe(interval);
			expect(hostsFileOf(own).update_interval).toBe(interval);
		}
	});

	test('offers a day besides the default, which the defaults offer as their own empty value', () => {
		expect(LIST_INTERVALS).toEqual(['', '1h', '6h', '12h', '24h', '72h', '168h']);
		expect(DEFAULT_INTERVALS).toEqual(['', '1h', '6h', '12h', '72h', '168h']);
		// One saved outside them stays, last.
		expect(intervalChoices(LIST_INTERVALS, '12h')).toEqual([...LIST_INTERVALS]);
		expect(intervalChoices(DEFAULT_INTERVALS, '90m')).toEqual([...DEFAULT_INTERVALS, '90m']);
	});

	test('the default names the interval it follows, as Go writes it or as typed', () => {
		expect(intervalLabel('')).toBe('Every day');
		expect(intervalLabel('24h')).toBe('Every day');
		expect(intervalLabel('12h')).toBe('Every 12 hours');
		expect(intervalLabel('168h')).toBe('Weekly');
		expect(intervalLabel('90m')).toBe('90m');
		expect(intervalDefaultLabel('24h0m0s')).toBe('Default (every day)');
		expect(intervalDefaultLabel('12h')).toBe('Default (every 12 hours)');
		expect(intervalDefaultLabel('12h0m0s')).toBe('Default (every 12 hours)');
		expect(intervalDefaultLabel('1h')).toBe('Default (every hour)');
		expect(intervalDefaultLabel('168h')).toBe('Default (weekly)');
		expect(intervalDefaultLabel('90m')).toBe('Default (90m)');
		i18n.setLanguage('zh');
		expect(intervalLabel('')).toBe('每天');
		expect(intervalDefaultLabel('24h0m0s')).toBe('默认（每天）');
		expect(intervalDefaultLabel('12h')).toBe('默认（每 12 小时）');
	});

	test('what a URL follows: the defaults as saved, and the built-in interval where they set none', () => {
		expect(sourceDefaults({}, '24h0m0s')).toEqual({ downloadRule: '', updateInterval: '24h0m0s' });
		expect(sourceDefaults(null, '24h0m0s')).toEqual({
			downloadRule: '',
			updateInterval: '24h0m0s'
		});
		expect(sourceDefaults({ download_rule: 'office', update_interval: '12h' }, '24h0m0s')).toEqual({
			downloadRule: 'office',
			updateInterval: '12h'
		});
	});
});

describe('the defaults', () => {
	test('read back as saved, an empty field left out as the server leaves it out', () => {
		for (const stored of [
			{},
			{ download_rule: 'office' },
			{ update_interval: '12h' },
			{ download_rule: 'office', update_interval: '90m' }
		]) {
			expect(readDefaults(defaultsDraftFrom(stored))).toEqual(stored);
		}
		expect(defaultsDraftFrom(null)).toEqual({ downloadRule: '', updateInterval: '' });
		expect(readDefaults({ downloadRule: '', updateInterval: '' })).toEqual({});
	});
});
