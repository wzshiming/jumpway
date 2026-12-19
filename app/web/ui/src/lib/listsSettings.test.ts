import { describe, expect, test } from 'vitest';
import { listsFixture, listStatusFixture, routingFixture } from '../../e2e/fixtures/api';
import {
	followDetected,
	formatChoices,
	formatsOfOption,
	hostsFileOf,
	listsDraftFrom,
	listsSnapshot,
	listUsers,
	markListsSaved,
	newListDraft,
	newSourceDraft,
	optionsOf,
	readLists,
	savedSourceStatus,
	sourceDraftFrom,
	sourcesDetected,
	sourceState,
	splitValues,
	statusByName,
	type ListsDraft,
	type ListsErrors,
	type SourceDraft
} from './listsSettings';
import type { List, Lists, Rule } from './types';

// Lists as a record by name, for the cases to read shorter: the config has them in order, named.
type Unnamed = Record<string, Omit<List, 'name'>>;
const named = (lists: Unnamed): Lists =>
	Object.entries(lists).map(([name, value]) => ({ name, ...value }));
const byName = (lists: Lists): Unnamed =>
	Object.fromEntries(lists.map(({ name, ...value }) => [name, value]));
const written = (draft: ListsDraft): Lists => {
	const result = readLists(draft, routingFixture);
	if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
	return result.lists;
};
const saved = (draft: ListsDraft): Unnamed => byName(written(draft));
const errorsOf = (draft: ListsDraft): ListsErrors => {
	const result = readLists(draft, routingFixture);
	return result.ok ? {} : result.errors;
};
// The draft of one list, as the form starts a list it adds.
const one = (change: Partial<ListsDraft['lists'][number]>): ListsDraft => ({
	lists: [{ ...newListDraft(), ...change }]
});
const source = (change: Partial<SourceDraft>): SourceDraft => ({ ...newSourceDraft(), ...change });

describe('the lists', () => {
	test('every stored list reads back unchanged, defaults left out', () => {
		// In the order of the config, each with its name.
		expect(written(listsDraftFrom(listsFixture))).toEqual(listsFixture);
		for (const lists of [
			{},
			byName(listsFixture),
			{
				corp: { sources: [{ file: './lists/corp.txt' }] },
				ads: {
					sources: [
						{ url: 'https://lists.example/ads.txt', format: 'abp', update_interval: '6h' },
						{ url: 'https://mirror.example/ads.txt', download_rule: 'proxy' },
						{ url: 'https://backup.example/ads.txt', download_direct: true },
						{ file: './more-ads.txt', format: 'abp' }
					]
				},
				geo: {
					entries: ['extra.example'],
					sources: [
						{ url: 'https://lists.example/geo.dat', format: 'dat', options: { tag: ['cn', 'ads'] } }
					]
				}
			}
		] as Unnamed[]) {
			expect(saved(listsDraftFrom(named(lists)))).toEqual(lists);
		}
		// A format that is the default, and an option written as one value, are normalized.
		expect(
			saved(
				listsDraftFrom(
					named({
						plain: { sources: [{ file: '~/list.txt', format: 'auto' }] },
						geo: { sources: [{ file: './o.dat', format: 'dat', options: { tag: 'cn' } }] }
					})
				)
			)
		).toEqual({
			plain: { sources: [{ file: '~/list.txt' }] },
			geo: { sources: [{ file: './o.dat', format: 'dat', options: { tag: ['cn'] } }] }
		});
		expect(listsDraftFrom(null)).toEqual({ lists: [] });
	});

	test('a source keeps only what its kind and its format use', () => {
		const typed = source({
			kind: 'file',
			file: './left.txt',
			url: 'https://lists.example/left.txt',
			format: 'dat',
			options: { tag: 'cn' },
			interval: '6h',
			download: 'proxy'
		});
		const draft = one({
			name: 'mine',
			sources: [typed],
			entries: ' example.com \n\n  keyword:ads\n'
		});
		expect(saved(draft)).toEqual({
			mine: {
				entries: ['example.com', 'keyword:ads'],
				sources: [{ file: './left.txt', format: 'dat', options: { tag: ['cn'] } }]
			}
		});
		typed.kind = 'url';
		typed.format = 'abp';
		// The option of another format is not this one's.
		expect(saved(draft).mine.sources).toEqual([
			{
				url: 'https://lists.example/left.txt',
				update_interval: '6h',
				download_rule: 'proxy',
				format: 'abp'
			}
		]);
		// Auto-detection takes the options of every format.
		typed.format = '';
		expect(saved(draft).mine.sources?.[0].options).toEqual({ tag: ['cn'] });
		// A hosts file has no format.
		expect(hostsFileOf(typed)).toEqual({
			url: 'https://lists.example/left.txt',
			update_interval: '6h',
			download_rule: 'proxy'
		});
		typed.kind = 'file';
		expect(hostsFileOf(typed)).toEqual({ file: './left.txt' });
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
		draft = one({ name: 'mine', entries: ' \n' });
		expect(errorsOf(draft)).toEqual({ [id(draft)]: { entries: 'listEntriesRequired' } });
		// Each source is marked on its own.
		const empty = source({ kind: 'file', file: ' ' });
		const good = source({ url: 'https://lists.example/a.txt' });
		draft = one({ name: 'mine', sources: [good, empty] });
		expect(errorsOf(draft)).toEqual({
			[id(draft)]: { sources: { [empty.id]: 'listFileRequired' } }
		});
		for (const url of ['', 'lists.example/a.txt', 'ftp://lists.example/a.txt', 'https://']) {
			const bad = source({ url });
			draft = one({ name: 'mine', sources: [bad] });
			expect(errorsOf(draft)).toEqual({ [id(draft)]: { sources: { [bad.id]: 'listURLInvalid' } } });
		}
		// A file or a URL needs no manual rule.
		expect(
			saved(one({ name: 'mine', sources: [source({ url: 'http://lists.example/a.txt' })] }))
		).toEqual({
			mine: { sources: [{ url: 'http://lists.example/a.txt' }] }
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
		const other = listsDraftFrom(listsFixture);
		other.lists[0].sources.reverse();
		expect(listsSnapshot(other, routingFixture)).not.toBe(before);
		// A name typed twice is still two rows of the form.
		const twice: ListsDraft = {
			lists: [
				{ ...newListDraft(), name: 'a', entries: 'x.example' },
				{ ...newListDraft(), name: 'a', entries: 'x.example' }
			]
		};
		expect(JSON.parse(listsSnapshot(twice, routingFixture))).toHaveLength(2);
	});

	test('a saved list runs under the name of the form, each source by its place there', () => {
		const draft = listsDraftFrom(listsFixture);
		const places = () =>
			draft.lists.map((entry) => [entry.saved, entry.sources.map((s) => s.saved)]);
		expect(places()).toEqual([
			['gfw', [0, 1]],
			['mine', []]
		]);
		const status = statusByName(listStatusFixture).get('gfw');
		expect(savedSourceStatus(status, draft.lists[0].sources[1])?.entries).toBe(2);
		draft.lists[0].sources.shift();
		draft.lists[0].sources.push(newSourceDraft());
		// Until saved, a source tells the state of the place it was saved at, and an added one none.
		expect(savedSourceStatus(status, draft.lists[0].sources[0])?.entries).toBe(2);
		expect(savedSourceStatus(status, draft.lists[0].sources[1])).toBeUndefined();
		draft.lists[1].name = ' renamed ';
		draft.lists.push({ ...newListDraft(), name: 'added' });
		expect(draft.lists[2].saved).toBe('');
		markListsSaved(draft);
		expect(places()).toEqual([
			['gfw', [0, 1]],
			['renamed', []],
			['added', []]
		]);
		expect(savedSourceStatus(undefined, draft.lists[0].sources[0])).toBeUndefined();
		expect(sourceDraftFrom({ file: './a.txt' }).kind).toBe('file');
		expect(newSourceDraft().kind).toBe('url');
	});

	test('the formats and their options are the server’s, the default first, a stored one that is none of them kept', () => {
		expect(formatChoices(routingFixture, '').map((format) => format.name)).toEqual([
			'auto',
			'abp',
			'autoproxy',
			'dat',
			'text'
		]);
		expect(formatChoices(routingFixture, 'geosite').map((format) => format.name)).toEqual([
			'auto',
			'abp',
			'autoproxy',
			'dat',
			'text',
			'geosite'
		]);
		expect(formatChoices(null, '').map((format) => format.name)).toEqual(['auto']);
		expect(optionsOf(routingFixture, 'dat')).toEqual(['tag']);
		expect(optionsOf(routingFixture, '')).toEqual(['tag']);
		expect(optionsOf(routingFixture, 'text')).toEqual([]);
		expect(optionsOf(routingFixture, 'geosite')).toEqual([]);
		expect(optionsOf(null, 'dat')).toEqual([]);
		expect(formatsOfOption(routingFixture, '', 'tag')).toEqual(['auto', 'auto', 'dat']);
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

	test('how a source runs is one word', () => {
		const status = { entries: 3 };
		expect(sourceState({ ...status, loading: true, error: 'gone' })).toBe('loading');
		expect(sourceState({ ...status, error: 'gone', updated: '2026-12-18T08:00:00Z' })).toBe(
			'failed'
		);
		expect(sourceState({ ...status, updated: '2026-12-18T08:00:00Z' })).toBe('ready');
		expect(sourceState(status)).toBe('waiting');
		expect(statusByName(null).size).toBe(0);
		expect(statusByName(listStatusFixture).get('mine')?.entries).toBe(3);
	});

	test('the sources whose content was told a format, to read the format saved of', () => {
		const statuses = statusByName(listStatusFixture);
		const draft = listsDraftFrom(listsFixture);
		const [download, file] = draft.lists[0].sources;
		// The file names no format and its state tells one; the download names its own.
		const key = JSON.stringify(['gfw', 1, '["file","./lists/more.txt"]']);
		expect(sourcesDetected(draft, statuses, routingFixture)).toEqual([key]);
		// Not while it is read again, nor after its last read failed, nor before it was read.
		const told = (change: object) =>
			sourcesDetected(
				draft,
				statusByName([
					{
						name: 'gfw',
						entries: 2,
						sources: [{ entries: 0 }, { entries: 2, updated: 'x', format: 'text', ...change }]
					}
				]),
				routingFixture
			);
		expect(told({})).toEqual([key]);
		expect(told({ loading: true })).toEqual([]);
		expect(told({ error: 'gone' })).toEqual([]);
		expect(told({ updated: undefined })).toEqual([]);
		expect(told({ format: 'auto' })).toEqual([]);
		// Nor of a list or a source added here, whose state is none of their own.
		draft.lists[0].saved = '';
		expect(told({})).toEqual([]);
		draft.lists[0].saved = 'gfw';
		file.saved = -1;
		expect(told({})).toEqual([]);
		expect(download.saved).toBe(0);
	});

	test('the form takes the format the server saved in place of auto', () => {
		const stored = (format: string | undefined, file = './lists/more.txt'): Lists => [
			{
				name: 'gfw',
				sources: [
					{ url: 'https://lists.example/gfwlist.txt', format: 'autoproxy' },
					{ file, ...(format ? { format } : {}) }
				]
			}
		];
		let draft = listsDraftFrom(listsFixture);
		let file = draft.lists[0].sources[1];
		followDetected(draft, stored('text'), routingFixture);
		expect([file.format, file.savedFormat]).toEqual(['text', 'text']);
		expect(saved(draft).gfw.sources?.[1]).toEqual({ file: './lists/more.txt', format: 'text' });
		// Taken, it is no longer a source to ask about.
		expect(sourcesDetected(draft, statusByName(listStatusFixture), routingFixture)).toEqual([]);

		// The server saved none yet, or a source read from elsewhere now: nothing is taken.
		for (const other of [
			stored(undefined),
			stored('auto'),
			stored('text', './lists/other.txt'),
			[]
		]) {
			draft = listsDraftFrom(listsFixture);
			followDetected(draft, other, routingFixture);
			expect(draft.lists[0].sources[1].format).toBe('');
			expect(draft.lists[0].sources[1].savedFormat).toBe('');
		}
		// A source given another format, or another file, in the form keeps it there; the format is
		// still the one saved.
		draft = listsDraftFrom(listsFixture);
		file = draft.lists[0].sources[1];
		file.format = 'abp';
		followDetected(draft, stored('text'), routingFixture);
		expect([file.format, file.savedFormat]).toEqual(['abp', 'text']);
		draft = listsDraftFrom(listsFixture);
		file = draft.lists[0].sources[1];
		file.file = './lists/other.txt';
		followDetected(draft, stored('text'), routingFixture);
		expect([file.format, file.savedFormat]).toEqual(['', 'text']);
		// An option typed for auto-detection and not saved is not hidden by a format that takes none.
		draft = listsDraftFrom(listsFixture);
		file = draft.lists[0].sources[1];
		file.options = { tag: 'cn' };
		followDetected(draft, stored('text'), routingFixture);
		expect([file.format, file.savedFormat]).toEqual(['', 'text']);
		expect(saved(draft).gfw.sources?.[1]).toEqual({
			file: './lists/more.txt',
			options: { tag: ['cn'] }
		});
		// A source saved in a format of its own is left as it is.
		draft = listsDraftFrom(listsFixture);
		followDetected(
			draft,
			[{ name: 'gfw', sources: [{ url: 'https://lists.example/gfwlist.txt', format: 'abp' }] }],
			routingFixture
		);
		expect(draft.lists[0].sources[0].format).toBe('autoproxy');
		// Saved where it is now, a source is told of by what it is read from now.
		const moved = listsDraftFrom(listsFixture);
		moved.lists[0].sources[1].file = './lists/other.txt';
		markListsSaved(moved);
		followDetected(moved, stored('text', './lists/other.txt'), routingFixture);
		expect(moved.lists[0].sources[1].format).toBe('text');
	});
});
