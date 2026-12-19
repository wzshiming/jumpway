import type { MessageKey } from './i18n.svelte';
import { nodeIndex } from './nodeIndex.svelte';
import { isNodeName } from './nodes';
import type { WayHop, WayNode } from './types';
import { normalizeWay, serializeWay } from './way';

// The hops of a way as the rule editor edits them: those of the listen way, of the forward way and of
// the ways of its routes.

export interface UrlDraft {
	id: number;
	value: string;
}

// Rows are keyed by id, never by their text: editing a URL must not remount its input.
export interface HopDraft {
	id: number;
	urls: UrlDraft[];
}

let sequence = 0;

export const newUrl = (value = ''): UrlDraft => ({ id: ++sequence, value });

export const newHop = (urls: readonly string[] = ['']): HopDraft => ({
	id: ++sequence,
	urls: urls.map(newUrl)
});

export const hopsFrom = (way: WayNode[] | null | undefined): HopDraft[] =>
	normalizeWay(way).map((hop) => newHop(hop.lb));

export const wayOf = (hops: readonly HopDraft[]): WayHop[] =>
	serializeWay(hops.map((hop) => ({ lb: hop.urls.map((url) => url.value) })));

export interface WayErrors {
	// Keyed by UrlDraft.id.
	urls?: Record<number, MessageKey>;
}

// Go's url.Parse scheme: a letter, then letters, digits, "+", "-" or ".", up to the colon.
const SCHEME = /^[a-z][a-z0-9+.-]*:/i;

// The rows of a hop or of a node: each a proxy URL, or the name of a node isKnown tells. Blank rows
// beside a usable one are dropped; a list left with none needs one. The errors are marked by
// UrlDraft.id; what is returned are the entries that read, in their order.
export function readEntries(
	urls: readonly UrlDraft[],
	isKnown: (name: string) => boolean,
	errors: { urls?: Record<number, MessageKey> }
): string[] {
	const entries: string[] = [];
	const usable = urls.some((url) => url.value.trim());
	for (const url of urls) {
		const value = url.value.trim();
		if (!value) {
			if (!usable) (errors.urls ??= {})[url.id] = 'hopUrlEmpty';
		} else if (SCHEME.test(value) || isKnown(value)) {
			entries.push(value);
		} else {
			(errors.urls ??= {})[url.id] = isNodeName(value) ? 'nodes.hopUnknown' : 'hopUrlNoScheme';
		}
	}
	return entries;
}

// A row that is no URL names a node, one of those the node index knows.
export function readWay(hops: readonly HopDraft[], errors: WayErrors): WayHop[] {
	for (const hop of hops) readEntries(hop.urls, (name) => nodeIndex.known.has(name), errors);
	return wayOf(hops);
}
