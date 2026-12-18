import { readLines } from './fields';
import type { MessageKey } from './i18n.svelte';
import { list } from './list';
import { eachMatch, eachRoute } from './ruleRoutes';
import type { List, ListFormat, Lists, ListStatus, Routing, Rule } from './types';

// The lists the routes match by name, as the Settings page edits them: each has the rules typed by
// hand, and may add what a file or a URL lists in a format of its own.

// What a list adds to its manual entries.
export type ListSource = 'none' | 'file' | 'url';

export const LIST_SOURCES: readonly ListSource[] = ['none', 'file', 'url'];

// Update intervals offered for the URL of a list; '' is the server's default, a day.
export const LIST_INTERVALS = ['', '1h', '6h', '12h', '72h', '168h'] as const;

export interface ListDraft {
	// Rows are keyed by id, never by their name: typing a name must not remount its card.
	id: number;
	// The name the list runs under, which its state is told by; '' for a list added here.
	saved: string;
	// What the saved list adds to its manual entries: what there is to load again.
	savedSource: ListSource;
	name: string;
	source: ListSource;
	file: string;
	url: string;
	// '' is the default format.
	format: string;
	// The values of the options of the formats as typed, separated by commas, by option name.
	options: Record<string, string>;
	// '' is the default interval.
	interval: string;
	// The proxy rule whose forward way downloads the URL; '' downloads it directly.
	downloadRule: string;
	// The manual entries, one per line.
	entries: string;
}

export interface ListsDraft {
	lists: ListDraft[];
}

export interface ListErrors {
	name?: MessageKey;
	// Of the file or the URL, whichever the source shows.
	location?: MessageKey;
	entries?: MessageKey;
}

// Keyed by ListDraft.id.
export type ListsErrors = Record<number, ListErrors>;

export type ListsReadResult = { ok: true; lists: Lists } | { ok: false; errors: ListsErrors };

let sequence = 0;

// What the formats are without the server's answer: plain text alone.
export const DEFAULT_FORMAT = 'text';

const sourceOf = (stored: List): ListSource => (stored.url ? 'url' : stored.file ? 'file' : 'none');

const optionText = (values: string | string[] | undefined): string =>
	Array.isArray(values) ? values.join(', ') : (values ?? '');

// Values typed in one field: separated by commas or line breaks.
export const splitValues = (value: string): string[] =>
	value
		.split(/[,\n]/)
		.map((item) => item.trim())
		.filter(Boolean);

export function listDraftFrom(name: string, stored: List): ListDraft {
	const source = sourceOf(stored);
	return {
		id: ++sequence,
		saved: name,
		savedSource: source,
		name,
		source,
		file: stored.file ?? '',
		url: stored.url ?? '',
		format: stored.format ?? '',
		options: Object.fromEntries(
			Object.entries(stored.options ?? {}).map(([option, values]) => [option, optionText(values)])
		),
		interval: stored.update_interval ?? '',
		downloadRule: stored.download_rule ?? '',
		entries: list(stored.entries).join('\n')
	};
}

export const newListDraft = (): ListDraft => listDraftFrom('', {});

// The lists in the order the server lists them, by name.
export const listsDraftFrom = (stored: Lists | null | undefined): ListsDraft => ({
	lists: Object.entries(stored ?? {}).map(([name, value]) => listDraftFrom(name, value))
});

// The formats to choose from: the server's, and the one a list already names if it is none of them.
export function formatChoices(routing: Routing | null, current: string): ListFormat[] {
	const formats = list(routing?.formats);
	const known = formats.length ? formats : [{ name: DEFAULT_FORMAT }];
	const name = current || defaultFormat(routing);
	return known.some((format) => format.name === name) ? known : [...known, { name }];
}

export const defaultFormat = (routing: Routing | null): string =>
	routing?.default_format || DEFAULT_FORMAT;

// The options the format of a draft takes, in the server's order.
export const optionsOf = (routing: Routing | null, format: string): string[] =>
	list(
		list(routing?.formats).find((entry) => entry.name === (format || defaultFormat(routing)))
			?.options
	);

// A list as the server takes it: defaults are left out, and so is what its source does not use.
export function listOf(draft: ListDraft, routing: Routing | null): List {
	const body: List = {};
	const entries = readLines(draft.entries);
	if (entries.length) body.entries = entries;
	if (draft.source === 'none') return body;
	if (draft.source === 'file') body.file = draft.file.trim();
	else {
		body.url = draft.url.trim();
		if (draft.interval) body.update_interval = draft.interval;
		if (draft.downloadRule) body.download_rule = draft.downloadRule;
	}
	if (draft.format && draft.format !== defaultFormat(routing)) body.format = draft.format;
	const options: Record<string, string[]> = {};
	for (const option of optionsOf(routing, draft.format)) {
		const values = splitValues(draft.options[option] ?? '');
		if (values.length) options[option] = values;
	}
	if (Object.keys(options).length) body.options = options;
	return body;
}

// Mirrors route.CheckListName: lower-case letters, digits, "-" and "_", starting with a letter or
// a digit.
const NAME = /^[a-z0-9][a-z0-9_-]*$/;

export function readLists(draft: ListsDraft, routing: Routing | null): ListsReadResult {
	const errors: ListsErrors = {};
	const lists: Lists = {};
	const names = draft.lists.map((entry) => entry.name.trim());
	draft.lists.forEach((entry, index) => {
		const own: ListErrors = {};
		const name = names[index];
		if (!name) own.name = 'listNameRequired';
		else if (!NAME.test(name)) own.name = 'listNameInvalid';
		else if (names.indexOf(name) !== index) own.name = 'listNameTaken';
		const body = listOf(entry, routing);
		if (entry.source === 'file' && !body.file) own.location = 'listFileRequired';
		if (entry.source === 'url' && !/^https?:\/\/\S+$/.test(body.url ?? ''))
			own.location = 'listURLInvalid';
		if (entry.source === 'none' && !body.entries) own.entries = 'listEntriesRequired';
		if (Object.keys(own).length) errors[entry.id] = own;
		else lists[name] = body;
	});
	return Object.keys(errors).length ? { ok: false, errors } : { ok: true, lists };
}

// What a save would write, names as typed: two drafts of one name are two entries here.
export const listsSnapshot = (draft: ListsDraft, routing: Routing | null): string =>
	JSON.stringify(draft.lists.map((entry) => [entry.name.trim(), listOf(entry, routing)]));

// Once saved, every list runs under the name it has in the form, with the source it has there.
export function markListsSaved(draft: ListsDraft) {
	for (const entry of draft.lists) {
		entry.saved = entry.name.trim();
		entry.savedSource = entry.source;
	}
}

// The rules whose routes match by each list, by list name: such a list keeps its name and stays.
export function listUsers(rules: readonly Rule[]): Record<string, string[]> {
	const users: Record<string, string[]> = {};
	for (const rule of rules) {
		eachRoute(rule.forward.routes, (route) => {
			eachMatch(route.match, (match) => {
				const named = match.list;
				for (const name of Array.isArray(named) ? named : named ? [named] : []) {
					if (typeof name !== 'string') continue;
					const rulesOf = (users[name] ??= []);
					if (!rulesOf.includes(rule.name)) rulesOf.push(rule.name);
				}
			});
		});
	}
	return users;
}

// How a list runs, in one word.
//   loading   its URL is being downloaded
//   failed    its last read failed; it holds what it held
//   ready     it was read
//   waiting   it has a file or URL that was not read yet
//   manual    it has manual entries alone
export type ListState = 'loading' | 'failed' | 'ready' | 'waiting' | 'manual';

export function listState(status: ListStatus, source: ListSource): ListState {
	if (status.loading) return 'loading';
	if (status.error) return 'failed';
	if (source === 'none') return 'manual';
	return status.updated ? 'ready' : 'waiting';
}

export const statusByName = (
	statuses: readonly ListStatus[] | null | undefined
): Map<string, ListStatus> => new Map((statuses ?? []).map((status) => [status.name, status]));
