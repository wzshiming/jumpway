import { describe, expect, test } from 'vitest';
import { listsFixture, routingFixture } from '../../e2e/fixtures/api';
import {
	formatChoices,
	listsDraftFrom,
	listsSnapshot,
	listState,
	listUsers,
	markListsSaved,
	newListDraft,
	optionsOf,
	readLists,
	splitValues,
	statusByName,
	type ListsDraft,
	type ListsErrors
} from './listsSettings';
import type { Lists, Rule } from './types';

const saved = (draft: ListsDraft): Lists => {
	const result = readLists(draft, routingFixture);
	if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
	return result.lists;
};
const errorsOf = (draft: ListsDraft): ListsErrors => {
	const result = readLists(draft, routingFixture);
	return result.ok ? {} : result.errors;
};
// The draft of one list, as the form starts a list it adds.
const one = (change: Partial<ListsDraft['lists'][number]>): ListsDraft => ({
	lists: [{ ...newListDraft(), ...change }]
});

describe('the lists of the settings', () => {
	test('every stored list reads back unchanged, defaults left out', () => {
		for (const lists of [
			{},
			listsFixture,
			{
				corp: { file: './lists/corp.txt' },
				ads: {
					url: 'https://lists.example/ads.txt',
					format: 'abp',
					update_interval: '6h',
					download_rule: 'office'
				},
				geo: {
					url: 'https://lists.example/geo.dat',
					format: 'dat',
					options: { tag: ['cn', 'ads'] },
					entries: ['extra.example']
				}
			}
		] as Lists[]) {
			expect(saved(listsDraftFrom(lists))).toEqual(lists);
		}
		// A format that is the default, and an option written as one value, are normalized.
		expect(
			saved(
				listsDraftFrom({
					plain: { file: '~/list.txt', format: 'text' },
					geo: { file: './o.dat', format: 'dat', options: { tag: 'cn' } }
				})
			)
		).toEqual({
			plain: { file: '~/list.txt' },
			geo: { file: './o.dat', format: 'dat', options: { tag: ['cn'] } }
		});
		expect(listsDraftFrom(null)).toEqual({ lists: [] });
	});

	test('a list keeps only what its source uses', () => {
		const draft = one({
			name: 'mine',
			source: 'none',
			file: './left.txt',
			url: 'https://lists.example/left.txt',
			format: 'dat',
			options: { tag: 'cn' },
			interval: '6h',
			downloadRule: 'office',
			entries: ' example.com \n\n  keyword:ads\n'
		});
		expect(saved(draft)).toEqual({ mine: { entries: ['example.com', 'keyword:ads'] } });
		draft.lists[0].source = 'file';
		expect(saved(draft)).toEqual({
			mine: {
				entries: ['example.com', 'keyword:ads'],
				file: './left.txt',
				format: 'dat',
				options: { tag: ['cn'] }
			}
		});
		draft.lists[0].source = 'url';
		draft.lists[0].format = 'abp';
		// The option of another format is not this one's.
		expect(saved(draft)).toEqual({
			mine: {
				entries: ['example.com', 'keyword:ads'],
				url: 'https://lists.example/left.txt',
				update_interval: '6h',
				download_rule: 'office',
				format: 'abp'
			}
		});
	});

	test('what the server would refuse is marked on its field', () => {
		const id = (draft: ListsDraft, index = 0) => draft.lists[index].id;
		let draft = one({ name: ' ', entries: 'example.com' });
		expect(errorsOf(draft)).toEqual({ [id(draft)]: { name: 'listNameRequired' } });
		for (const name of ['Mine', '-mine', '_mine', 'my list', 'a/b']) {
			draft = one({ name, entries: 'example.com' });
			expect(errorsOf(draft)).toEqual({ [id(draft)]: { name: 'listNameInvalid' } });
		}
		for (const name of ['mine', '0day', 'a-b_c']) {
			expect(errorsOf(one({ name, entries: 'example.com' }))).toEqual({});
		}
		draft = one({ name: 'mine', source: 'none', entries: ' \n' });
		expect(errorsOf(draft)).toEqual({ [id(draft)]: { entries: 'listEntriesRequired' } });
		draft = one({ name: 'mine', source: 'file', file: ' ' });
		expect(errorsOf(draft)).toEqual({ [id(draft)]: { location: 'listFileRequired' } });
		for (const url of ['', 'lists.example/a.txt', 'ftp://lists.example/a.txt', 'https://']) {
			draft = one({ name: 'mine', source: 'url', url });
			expect(errorsOf(draft)).toEqual({ [id(draft)]: { location: 'listURLInvalid' } });
		}
		// A file or a URL needs no manual rule.
		expect(saved(one({ name: 'mine', source: 'url', url: 'http://lists.example/a.txt' }))).toEqual({
			mine: { url: 'http://lists.example/a.txt' }
		});

		// The second of two lists of one name is the one to rename.
		draft = {
			lists: [
				{ ...newListDraft(), name: 'mine', entries: 'example.com' },
				{ ...newListDraft(), name: ' mine ', entries: 'example.org' }
			]
		};
		expect(errorsOf(draft)).toEqual({ [id(draft, 1)]: { name: 'listNameTaken' } });
	});

	test('the snapshot tells an edit from the saved lists, not a row from another', () => {
		const draft = listsDraftFrom(listsFixture);
		const before = listsSnapshot(draft, routingFixture);
		expect(listsSnapshot(listsDraftFrom(listsFixture), routingFixture)).toBe(before);
		draft.lists[1].entries += '\n';
		expect(listsSnapshot(draft, routingFixture)).toBe(before);
		draft.lists[1].entries += 'more.example';
		expect(listsSnapshot(draft, routingFixture)).not.toBe(before);
		// A name typed twice is still two rows of the form.
		const twice: ListsDraft = {
			lists: [
				{ ...newListDraft(), name: 'a', entries: 'x.example' },
				{ ...newListDraft(), name: 'a', entries: 'x.example' }
			]
		};
		expect(JSON.parse(listsSnapshot(twice, routingFixture))).toHaveLength(2);
	});

	test('a saved list runs under the name and the source of the form', () => {
		const draft = listsDraftFrom(listsFixture);
		expect(draft.lists.map((entry) => [entry.saved, entry.savedSource])).toEqual([
			['gfw', 'url'],
			['mine', 'none']
		]);
		draft.lists[1].name = ' renamed ';
		draft.lists[1].source = 'file';
		draft.lists.push({ ...newListDraft(), name: 'added' });
		expect(draft.lists[2].saved).toBe('');
		markListsSaved(draft);
		expect(draft.lists.map((entry) => [entry.saved, entry.savedSource])).toEqual([
			['gfw', 'url'],
			['renamed', 'file'],
			['added', 'none']
		]);
	});

	test('the formats and their options are the server’s, a stored one that is none of them kept', () => {
		expect(formatChoices(routingFixture, '').map((format) => format.name)).toEqual([
			'abp',
			'autoproxy',
			'dat',
			'text'
		]);
		expect(formatChoices(routingFixture, 'geosite').map((format) => format.name)).toEqual([
			'abp',
			'autoproxy',
			'dat',
			'text',
			'geosite'
		]);
		expect(formatChoices(null, '').map((format) => format.name)).toEqual(['text']);
		expect(optionsOf(routingFixture, 'dat')).toEqual(['tag']);
		expect(optionsOf(routingFixture, '')).toEqual([]);
		expect(optionsOf(routingFixture, 'geosite')).toEqual([]);
		expect(optionsOf(null, 'dat')).toEqual([]);
		expect(splitValues(' proxy, work ,\n auto ,, ')).toEqual(['proxy', 'work', 'auto']);
	});

	test('the rules whose routes match by a list are told by its name, wherever their ways fork', () => {
		const rules = [
			{
				name: 'home',
				forward: {
					routes: [
						{ match: { list: ['gfw', 'mine'] }, way: ['http://tokyo.example:8080'] },
						{ match: { list: 'gfw', network: 'tcp' }, action: 'reject' },
						{ match: { domain: ['example.com'] }, action: 'direct' }
					]
				}
			},
			{
				name: 'work',
				forward: {
					routes: [
						{
							match: { network: 'tcp' },
							way: ['http://osaka.example:8080'],
							routes: [{ match: { list: ['mine'] }, action: 'direct' }, {}]
						}
					]
				}
			},
			{ name: 'plain', forward: { routes: null } },
			{ name: 'bare', forward: {} }
		] as Rule[];
		expect(listUsers(rules)).toEqual({ gfw: ['home'], mine: ['home', 'work'] });
		expect(listUsers([])).toEqual({});
	});

	test('how a list runs is one word', () => {
		const status = { name: 'gfw', entries: 3 };
		expect(listState({ ...status, loading: true, error: 'gone' }, 'url')).toBe('loading');
		expect(listState({ ...status, error: 'gone', updated: '2026-12-18T08:00:00Z' }, 'url')).toBe(
			'failed'
		);
		expect(listState({ ...status, updated: '2026-12-18T08:00:00Z' }, 'url')).toBe('ready');
		expect(listState(status, 'file')).toBe('waiting');
		expect(listState(status, 'none')).toBe('manual');
		expect(statusByName(null).size).toBe(0);
		expect(statusByName([status]).get('gfw')).toBe(status);
	});
});
