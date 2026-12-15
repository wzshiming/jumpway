import { isAborted } from './api';

export interface Loader<T> {
	// A request is in flight.
	readonly loading: boolean;
	// Why the latest request failed; cleared when the next one starts. An abort is not a failure.
	readonly error: unknown;
	// The latest request's result, kept until another request succeeds.
	readonly value: T | undefined;
	// Aborts the request in flight, if any, and starts a new one.
	load(): void;
	// Aborts the request in flight, if any; call it when the owner goes away.
	abort(): void;
}

// One request at a time: each load() supersedes the previous one, and only the request that is
// still current may store a result, an error or clear `loading`. `onLoad` sees each result first,
// for callers that copy it into state of their own.
export function createLoader<T>(
	fetch: (signal: AbortSignal) => Promise<T>,
	onLoad?: (value: T) => void
): Loader<T> {
	let loading = $state(false);
	let error = $state.raw<unknown>(null);
	let value = $state.raw<T | undefined>(undefined);
	let controller: AbortController | null = null;

	return {
		get loading() {
			return loading;
		},
		get error() {
			return error;
		},
		get value() {
			return value;
		},
		load() {
			controller?.abort();
			const own = new AbortController();
			controller = own;
			loading = true;
			error = null;
			fetch(own.signal)
				.then(
					(result) => {
						if (controller !== own) return;
						value = result;
						onLoad?.(result);
					},
					(reason: unknown) => {
						if (controller === own && !isAborted(reason)) error = reason;
					}
				)
				.finally(() => {
					if (controller !== own) return;
					controller = null;
					loading = false;
				});
		},
		abort() {
			controller?.abort();
			controller = null;
			loading = false;
		}
	};
}
