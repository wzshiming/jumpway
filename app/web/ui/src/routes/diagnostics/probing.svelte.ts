import { onDestroy, onMount } from 'svelte';
import { diagnosticsApi, errorMessage, isAborted } from '../../lib/api';
import {
	failedBandwidth,
	failedLatency,
	toggled,
	viaEntries,
	type ViaEntry
} from '../../lib/diagnostics';
import { t, type MessageKey } from '../../lib/i18n.svelte';
import { AREAS_STORAGE_KEY, AREA_KEYS, REGION_AREAS, regionsOf } from '../../lib/regions';
import { readStoredList, writeStoredList } from '../../lib/storage';
import type { Bandwidth, Latency, ProbeVias } from '../../lib/types';
import { SvelteMap, SvelteSet } from 'svelte/reactivity';

// What every diagnostics page starts from: the ways a probe can go out through, loaded when the page mounts.
export function useVias() {
	let vias = $state<ProbeVias | null>(null);
	let error = $state<unknown>(null);
	const signal = useSignal();

	async function load() {
		error = null;
		try {
			vias = await diagnosticsApi.vias(signal);
		} catch (cause) {
			if (!isAborted(cause)) error = cause;
		}
	}
	onMount(() => void load());

	const entries = $derived(viaEntries(vias));
	return {
		get vias() {
			return vias;
		},
		get error() {
			return error;
		},
		get entries() {
			return entries;
		},
		load
	};
}

// The signal of a view, which ends its requests when the view goes.
export function useSignal(): AbortSignal {
	const controller = new AbortController();
	onDestroy(() => controller.abort());
	return controller.signal;
}

// A run of a whole test, one at a time, whose signal ends when it is stopped or the page goes: its requests end with it,
// and the backend's through the way with them.
export function useRun() {
	let running = $state(false);
	let controller: AbortController | null = null;
	const stop = () => controller?.abort();
	onDestroy(stop);
	return {
		get running() {
			return running;
		},
		stop,
		async start(work: (signal: AbortSignal) => Promise<void>) {
			if (running) return;
			running = true;
			controller = new AbortController();
			try {
				await work(controller.signal);
			} finally {
				running = false;
			}
		}
	};
}

// A choice among keys, as kept under key.
export function useChoice(key: string, all: readonly string[], initial: readonly string[] = all) {
	let chosen = $state<string[]>(readStoredList(key) ?? [...initial]);
	return {
		get keys() {
			return chosen;
		},
		toggle(item: string) {
			chosen = toggled(all, chosen, item);
			writeStoredList(key, chosen);
		}
	};
}

// The parts of the world to measure, kept in storage and shared by the views that go by region: not everyone cares
// how far every region is.
export function useAreas() {
	const choice = useChoice(AREAS_STORAGE_KEY, AREA_KEYS);
	const regions = $derived(regionsOf(choice.keys));
	return {
		get keys() {
			return choice.keys;
		},
		get regions() {
			return regions;
		},
		get items() {
			return REGION_AREAS.map((area) => ({
				key: area.key,
				label: t(`area.${area.key}` as MessageKey)
			}));
		},
		toggle: choice.toggle
	};
}

// A latency probe whose failure is the result that tells it; null when it was stopped meanwhile.
async function probeLatency(
	way: ViaEntry,
	url: string,
	signal: AbortSignal
): Promise<Latency | null> {
	try {
		const result = await diagnosticsApi.latency(way.via, url, signal);
		return signal.aborted ? null : result;
	} catch (error) {
		return isAborted(error) ? null : failedLatency(way.via, url, errorMessage(error));
	}
}

// A bandwidth test, likewise.
export async function probeBandwidth(
	way: ViaEntry,
	direction: Bandwidth['direction'],
	bytes: number,
	signal: AbortSignal,
	download?: string
): Promise<Bandwidth | null> {
	try {
		const result = await diagnosticsApi.bandwidth(way.via, direction, bytes, signal, download);
		return signal.aborted ? null : result;
	} catch (error) {
		return isAborted(error) ? null : failedBandwidth(way.via, direction, errorMessage(error));
	}
}

// Any other probe: failed makes the result that stands for a failure.
export async function settle<T>(work: Promise<T>, failed: (error: string) => T): Promise<T | null> {
	try {
		return await work;
	} catch (error) {
		return isAborted(error) ? null : failed(errorMessage(error));
	}
}

// The latencies of addresses through ways, as a comparison fills them in: page ends the probes of the page, unless one
// is given a signal of its run.
export function useLatencyGrid(page: AbortSignal) {
	const results = new SvelteMap<string, Latency>();
	const running = new SvelteSet<string>();
	const keyOf = (url: string, way: ViaEntry) => url + '\u0000' + way.key;
	return {
		get: (url: string, way: ViaEntry) => results.get(keyOf(url, way)),
		busy: (url: string, way: ViaEntry) => running.has(keyOf(url, way)),
		async probe(url: string, way: ViaEntry, signal = page) {
			const key = keyOf(url, way);
			if (running.has(key)) return;
			running.add(key);
			try {
				const result = await probeLatency(way, url, signal);
				if (result) results.set(key, result);
			} finally {
				running.delete(key);
			}
		}
	};
}

// Where each way leaves from, as the Cloudflare data center nearest its exit tells: asked once a way, so that the
// rows of the nearest edge name the place they answered from.
export function useExitPlaces(signal: AbortSignal) {
	const places = new SvelteMap<string, string>();
	const asked = new Set<string>();
	return {
		get: (way: ViaEntry) => places.get(way.key) ?? '',
		async locate(way: ViaEntry) {
			if (asked.has(way.key)) return;
			asked.add(way.key);
			const exit = await settle(diagnosticsApi.exitIP(way.via, signal), () => null);
			const place = [exit?.colo, exit?.country].filter(Boolean).join(' · ');
			if (place) places.set(way.key, place);
			else asked.delete(way.key);
		}
	};
}
