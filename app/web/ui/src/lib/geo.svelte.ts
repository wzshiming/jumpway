import { SvelteMap } from 'svelte/reactivity';
import { geoApi } from './api';
import { hostOf } from './geo';
import type { GeoLocation } from './types';

// Addresses asked for in one tick go out in one request, at most BATCH at a time.
const BATCH = 256;
// While the runtime downloads its databases, or none runs, the server answers "pending"; ask again after this long, and
// twice as long after each such answer in a row, up to GEO_PENDING_MAX_MS.
export const GEO_PENDING_RETRY_MS = 1_500;
export const GEO_PENDING_MAX_MS = 10_000;
// After a failed download or request, wait longer.
export const GEO_FAILED_RETRY_MS = 60_000;
// How long an address being typed must stay unchanged before it is looked up.
export const GEO_TYPING_DELAY_MS = 600;
// Answers are kept this long; the databases change at most daily.
const FOUND_TTL_MS = 60 * 60_000;

const locations = new SvelteMap<string, GeoLocation>();
// When each address may be asked for again; plain state, as it is written while rendering.
const nextAsk = new Map<string, number>();
// How long to wait after the next pending answer of each address whose last one was.
const pendingDelay = new Map<string, number>();
const queued = new Set<string>();
let scheduled = false;
// Bumped by reset: an answer or retry of a lookup asked before it is dropped.
let generation = 0;

function enqueue(ip: string) {
	queued.add(ip);
	if (scheduled) return;
	scheduled = true;
	queueMicrotask(flush);
}

function retry(ips: string[], delay: number) {
	if (ips.length === 0) return;
	const started = generation;
	for (const ip of ips) nextAsk.set(ip, Date.now() + delay);
	setTimeout(() => {
		if (started === generation) ips.forEach(enqueue);
	}, delay);
}

async function flush() {
	scheduled = false;
	const ips = [...queued].slice(0, BATCH);
	ips.forEach((ip) => queued.delete(ip));
	if (queued.size > 0) {
		scheduled = true;
		queueMicrotask(flush);
	}
	if (ips.length === 0) return;
	const started = generation;
	let answer: Record<string, GeoLocation>;
	try {
		answer = (await geoApi.lookup(ips)).locations ?? {};
	} catch {
		if (started === generation) retry(ips, GEO_FAILED_RETRY_MS);
		return;
	}
	if (started !== generation) return;
	// The addresses to ask for again, by when.
	const pending = new Map<number, string[]>();
	const failed: string[] = [];
	for (const ip of ips) {
		const location = answer[ip];
		if (!location) {
			// Not an address the server accepts; do not ask again for this page's lifetime.
			nextAsk.set(ip, Infinity);
			continue;
		}
		if (location.status === 'pending' || location.names_pending) {
			const delay = pendingDelay.get(ip) ?? GEO_PENDING_RETRY_MS;
			pendingDelay.set(ip, Math.min(delay * 2, GEO_PENDING_MAX_MS));
			pending.set(delay, [...(pending.get(delay) ?? []), ip]);
		} else {
			pendingDelay.delete(ip);
			if (location.status === 'failed') failed.push(ip);
			else nextAsk.set(ip, Date.now() + FOUND_TTL_MS);
		}
		// Keep an earlier answer on screen while a refresh is pending.
		if (location.status !== 'pending' || !locations.has(ip)) locations.set(ip, location);
	}
	pending.forEach((ips, delay) => retry(ips, delay));
	retry(failed, GEO_FAILED_RETRY_MS);
}

export const geo = {
	// The location of the IP address or domain name in `address` (with or without a port), asking
	// the server the first time; undefined until the server answers, and for domain names while
	// resolving them is turned off.
	of(address: string | undefined | null): GeoLocation | undefined {
		const ip = hostOf(address);
		if (!ip) return undefined;
		const when = nextAsk.get(ip);
		if (when === undefined || (when <= Date.now() && !queued.has(ip))) {
			nextAsk.set(ip, Date.now() + GEO_PENDING_RETRY_MS);
			enqueue(ip);
		}
		return locations.get(ip);
	},
	// Forgets every answer, as the databases they came from changed; lookups still out are dropped.
	reset() {
		generation++;
		locations.clear();
		nextAsk.clear();
		pendingDelay.clear();
		queued.clear();
		scheduled = false;
	}
};
