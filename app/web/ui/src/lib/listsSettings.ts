import { downloadChoice, downloadFields } from './downloads';
import { readLines } from './fields';
import { defaultOption, t, tOr, type MessageKey } from './i18n.svelte';
import { list } from './list';
import { eachMatch, eachRoute } from './ruleRoutes';
import type {
	DefaultSettings,
	HostsFile,
	List,
	ListFormat,
	Lists,
	ListSource,
	ListStatus,
	Routing,
	Rule,
	SourceStatus
} from './types';

// The lists the routes match by name, as the lists page edits them: each has the rules typed by
// hand, and adds what each of its files and URLs lists, in a format of its own.

// Where a source is read from.
export type SourceKind = 'file' | 'url';

export const SOURCE_KINDS: readonly SourceKind[] = ['file', 'url'];

// Update intervals offered for a URL: '' follows the update interval of the defaults, see SourceDefaults, and a day
// is offered too, for when the defaults choose another.
export const LIST_INTERVALS = ['', '1h', '6h', '12h', '24h', '72h', '168h'] as const;

// Update intervals offered for the defaults: '' is the server's own default, a day.
export const DEFAULT_INTERVALS = LIST_INTERVALS.filter((value) => value !== '24h');

// The intervals offered, and last the one chosen if it is none of them, so that it is not silently replaced.
export const intervalChoices = (offered: readonly string[], chosen: string): string[] =>
	offered.includes(chosen) ? [...offered] : [...offered, chosen];

// The label of an interval as Go writes it or as typed: '24h0m0s', as '24h', and '' are every day.
export function intervalLabel(value: string): string {
	const hours = /^(\d+)h(?:0m)?(?:0s)?$/.exec(value);
	const key = hours ? Number(hours[1]) + 'h' : value;
	return key === '' || key === '24h' ? t('everyDay') : tOr('interval.' + key, value);
}

// What the default choice of an interval does, by the interval it follows: "Default (every day)".
export const intervalDefaultLabel = (interval: string): string =>
	defaultOption(intervalLabel(interval));

// What a URL of a list or a hosts file of a DNS follows where it chooses nothing of its own: the defaults as saved,
// and the server's own interval where they set none.
export interface SourceDefaults {
	// The rule it downloads through; '' downloads it directly.
	downloadRule: string;
	// How often it is downloaded again, a Go duration.
	updateInterval: string;
}

// builtInInterval is the server's own, see Routing.default_update_interval.
export const sourceDefaults = (
	saved: DefaultSettings | null,
	builtInInterval: string
): SourceDefaults => ({
	downloadRule: saved?.download_rule ?? '',
	updateInterval: saved?.update_interval || builtInInterval
});

// A file or a URL of a list, or a hosts file of a DNS, as typed.
export interface SourceDraft {
	// Rows are keyed by id, never by their place: removing one must not remount the others.
	id: number;
	// Its place among the sources as saved, which its state is told by; -1 for one added here.
	saved: number;
	// Where it was read from as saved, see sourceLocation, and the format it was saved in: its state
	// tells of that file or URL read in that format. '' for one added here.
	savedLocation: string;
	savedFormat: string;
	kind: SourceKind;
	file: string;
	url: string;
	// '' is the default format.
	format: string;
	// The values of the options of the formats as typed, separated by commas, by option name.
	options: Record<string, string>;
	// '' follows the update interval of the defaults.
	interval: string;
	// How the URL is downloaded, see DOWNLOAD_DEFAULT: as the download rule of the defaults says, directly, or
	// through a proxy rule of its own.
	download: string;
}

export interface ListDraft {
	id: number;
	// The name the list runs under, which its state is told by; '' for a list added here.
	saved: string;
	name: string;
	sources: SourceDraft[];
	// The manual entries, one per line.
	entries: string;
}

export interface ListsDraft {
	lists: ListDraft[];
}

export interface ListErrors {
	name?: MessageKey;
	entries?: MessageKey;
	// Of the file or the URL of each source, by SourceDraft.id.
	sources?: Record<number, MessageKey>;
}

// Keyed by ListDraft.id.
export type ListsErrors = Record<number, ListErrors>;

export type ListsReadResult = { ok: true; lists: Lists } | { ok: false; errors: ListsErrors };

let sequence = 0;

// What the formats are without the server's answer: auto-detection alone.
export const DEFAULT_FORMAT = 'auto';

const optionText = (values: string | string[] | undefined): string =>
	Array.isArray(values) ? values.join(', ') : (values ?? '');

// Values typed in one field: separated by commas or line breaks.
export const splitValues = (value: string): string[] =>
	value
		.split(/[,\n]/)
		.map((item) => item.trim())
		.filter(Boolean);

export function sourceDraftFrom(stored: ListSource, saved = -1): SourceDraft {
	const kind: SourceKind = stored.file && !stored.url ? 'file' : 'url';
	return {
		id: ++sequence,
		saved,
		savedLocation:
			saved < 0 ? '' : sourceLocation({ kind, file: stored.file ?? '', url: stored.url ?? '' }),
		savedFormat: stored.format ?? '',
		kind,
		file: stored.file ?? '',
		url: stored.url ?? '',
		format: stored.format ?? '',
		options: Object.fromEntries(
			Object.entries(stored.options ?? {}).map(([option, values]) => [option, optionText(values)])
		),
		interval: stored.update_interval ?? '',
		download: downloadChoice(stored)
	};
}

export const newSourceDraft = (): SourceDraft => sourceDraftFrom({});

export function listDraftFrom(stored: List): ListDraft {
	return {
		id: ++sequence,
		saved: stored.name,
		name: stored.name,
		sources: list(stored.sources).map((source, index) => sourceDraftFrom(source, index)),
		entries: list(stored.entries).join('\n')
	};
}

export const newListDraft = (): ListDraft => listDraftFrom({ name: '' });

// The lists in the order the config has them.
export const listsDraftFrom = (stored: Lists | null | undefined): ListsDraft => ({
	lists: list(stored).map(listDraftFrom)
});

// The formats to choose from: the server's, the default first, and the one a source already names
// if it is none of them.
export function formatChoices(routing: Routing | null, current: string): ListFormat[] {
	const formats = list(routing?.formats);
	const fallback = defaultFormat(routing);
	const known = formats.length ? formats : [{ name: fallback }];
	const ordered = [
		...known.filter((format) => format.name === fallback),
		...known.filter((format) => format.name !== fallback)
	];
	const name = current || fallback;
	return ordered.some((format) => format.name === name) ? ordered : [...ordered, { name }];
}

// The formats that take an option, the one of a draft first: the label and the hint of an option of
// auto-detection are those of a format that defines it.
export const formatsOfOption = (
	routing: Routing | null,
	format: string,
	option: string
): string[] => [
	format || defaultFormat(routing),
	...list(routing?.formats)
		.filter((entry) => list(entry.options).includes(option))
		.map((entry) => entry.name)
];

export const defaultFormat = (routing: Routing | null): string =>
	routing?.default_format || DEFAULT_FORMAT;

// The options the format of a draft takes, in the server's order.
export const optionsOf = (routing: Routing | null, format: string): string[] =>
	list(
		list(routing?.formats).find((entry) => entry.name === (format || defaultFormat(routing)))
			?.options
	);

// A source as the server takes it: defaults are left out, and so is what its kind does not use: a file is not
// downloaded.
export function sourceOf(draft: SourceDraft, routing: Routing | null): ListSource {
	const body: ListSource = {};
	if (draft.kind === 'file') body.file = draft.file.trim();
	else {
		body.url = draft.url.trim();
		if (draft.interval) body.update_interval = draft.interval;
		Object.assign(body, downloadFields(draft.download));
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

// A hosts file as the server takes it: a source without a format.
export function hostsFileOf(draft: SourceDraft): HostsFile {
	const body: HostsFile = {};
	if (draft.kind === 'file') body.file = draft.file.trim();
	else {
		body.url = draft.url.trim();
		if (draft.interval) body.update_interval = draft.interval;
		Object.assign(body, downloadFields(draft.download));
	}
	return body;
}

// Why the file or the URL of a source does not read; null when it does.
export function sourceError(draft: SourceDraft): MessageKey | null {
	if (draft.kind === 'file') return draft.file.trim() ? null : 'listFileRequired';
	return /^https?:\/\/\S+$/.test(draft.url.trim()) ? null : 'listURLInvalid';
}

// A list as the server takes it.
export function listOf(draft: ListDraft, routing: Routing | null): List {
	const body: List = { name: draft.name.trim() };
	const entries = readLines(draft.entries);
	if (entries.length) body.entries = entries;
	if (draft.sources.length) body.sources = draft.sources.map((source) => sourceOf(source, routing));
	return body;
}

// Mirrors route.CheckListName: lower-case letters, digits, "-" and "_", starting with a letter or
// a digit.
const NAME = /^[a-z0-9][a-z0-9_-]*$/;

export function readLists(draft: ListsDraft, routing: Routing | null): ListsReadResult {
	const errors: ListsErrors = {};
	const lists: Lists = [];
	const names = draft.lists.map((entry) => entry.name.trim());
	draft.lists.forEach((entry, index) => {
		const own: ListErrors = {};
		const name = names[index];
		if (!name) own.name = 'listNameRequired';
		else if (!NAME.test(name)) own.name = 'listNameInvalid';
		else if (names.indexOf(name) !== index) own.name = 'listNameTaken';
		const body = listOf(entry, routing);
		for (const source of entry.sources) {
			const error = sourceError(source);
			if (error) (own.sources ??= {})[source.id] = error;
		}
		if (!entry.sources.length && !body.entries) own.entries = 'listEntriesRequired';
		if (Object.keys(own).length) errors[entry.id] = own;
		else lists.push(body);
	});
	return Object.keys(errors).length ? { ok: false, errors } : { ok: true, lists };
}

// What a save would write.
export const listsSnapshot = (draft: ListsDraft, routing: Routing | null): string =>
	JSON.stringify(draft.lists.map((entry) => listOf(entry, routing)));

// Where a source is read from, as one string: two sources of one are read alike.
export const sourceLocation = (source: Pick<SourceDraft, 'kind' | 'file' | 'url'>): string =>
	JSON.stringify([source.kind, (source.kind === 'file' ? source.file : source.url).trim()]);

// Once saved, every source runs in the place it has in the form, read as it is there.
export function markSourcesSaved(sources: SourceDraft[]) {
	sources.forEach((source, index) => {
		source.saved = index;
		source.savedLocation = sourceLocation(source);
		source.savedFormat = source.format;
	});
}

// Whether a format, as a draft or the config holds it, is auto-detection.
export const isAutoFormat = (format: string, routing: Routing | null): boolean =>
	!format || format === defaultFormat(routing);

// Where a source as the server has it is read from, see sourceLocation.
const storedLocation = (stored: ListSource): string =>
	sourceLocation({
		kind: stored.file && !stored.url ? 'file' : 'url',
		file: stored.file ?? '',
		url: stored.url ?? ''
	});

// The saved sources of draft that run in no format of their own, and whose content has been told
// one: the server saves the format told as theirs. Each is keyed by its list, its place and where
// it is read from.
export function sourcesDetected(
	draft: ListsDraft,
	statuses: Map<string, ListStatus>,
	routing: Routing | null
): string[] {
	const keys: string[] = [];
	for (const entry of draft.lists) {
		if (!entry.saved) continue;
		const status = statuses.get(entry.saved);
		for (const source of entry.sources) {
			if (source.saved < 0 || !isAutoFormat(source.savedFormat, routing)) continue;
			const state = savedSourceStatus(status, source);
			if (!state?.format || !state.updated || state.error || state.loading) continue;
			if (isAutoFormat(state.format, routing)) continue;
			keys.push(JSON.stringify([entry.saved, source.saved, source.savedLocation]));
		}
	}
	return keys;
}

// Takes the formats the server saved in place of auto, as stored holds them: a source saved in no
// format of its own, read from where the server has a format for it now, has that format, saved;
// in the form too, unless it was edited there.
export function followDetected(draft: ListsDraft, stored: Lists, routing: Routing | null) {
	for (const entry of draft.lists) {
		if (!entry.saved) continue;
		const sources = list(stored.find((saved) => saved.name === entry.saved)?.sources);
		for (const source of entry.sources) {
			const saved = source.saved < 0 ? undefined : sources[source.saved];
			if (!saved?.format || isAutoFormat(saved.format, routing)) continue;
			if (!isAutoFormat(source.savedFormat, routing)) continue;
			if (storedLocation(saved) !== source.savedLocation) continue;
			source.savedFormat = saved.format;
			// A source edited in the form keeps the edit, which the format would hide options of.
			const asSaved = JSON.stringify(sourceOf(sourceDraftFrom({ ...saved, format: '' }), routing));
			if (
				isAutoFormat(source.format, routing) &&
				JSON.stringify(sourceOf(source, routing)) === asSaved
			)
				source.format = saved.format;
		}
	}
}

// Once saved, every list runs under the name it has in the form, with the sources it has there.
export function markListsSaved(draft: ListsDraft) {
	for (const entry of draft.lists) {
		entry.saved = entry.name.trim();
		markSourcesSaved(entry.sources);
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

// How a source runs, in one word.
//   loading   its URL is being downloaded
//   failed    its last read failed; it holds what it held
//   ready     it was read
//   waiting   it was not read yet
export type SourceState = 'loading' | 'failed' | 'ready' | 'waiting';

export function sourceState(status: SourceStatus): SourceState {
	if (status.loading) return 'loading';
	if (status.error) return 'failed';
	return status.updated ? 'ready' : 'waiting';
}

// The state of a source as saved, by its place there; undefined for one added here, or before the
// state is known.
export const savedSourceStatus = (
	status: ListStatus | undefined,
	source: SourceDraft
): SourceStatus | undefined =>
	source.saved < 0 ? undefined : (list(status?.sources)[source.saved] ?? undefined);

export const statusByName = (
	statuses: readonly ListStatus[] | null | undefined
): Map<string, ListStatus> => new Map((statuses ?? []).map((status) => [status.name, status]));
