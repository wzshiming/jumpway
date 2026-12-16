import { isAborted } from './api';

// One request of a kind at a time: starting another aborts the one before, whose outcome is then stale.
export class LatestRequest {
	#controller: AbortController | null = null;

	start() {
		this.#controller?.abort();
		const own = new AbortController();
		this.#controller = own;
		return {
			signal: own.signal,
			// Whether no request has started or been aborted since this one.
			current: () => this.#controller === own,
			// Ends this request, if it is still the latest.
			finish: () => {
				if (this.#controller === own) this.#controller = null;
			}
		};
	}

	abort() {
		this.#controller?.abort();
		this.#controller = null;
	}
}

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
	run: (signal: AbortSignal) => Promise<T>,
	onLoad?: (value: T) => void
): Loader<T> {
	let loading = $state(false);
	let error = $state.raw<unknown>(null);
	let value = $state.raw<T | undefined>(undefined);
	const latest = new LatestRequest();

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
			const request = latest.start();
			loading = true;
			error = null;
			run(request.signal)
				.then(
					(result) => {
						if (!request.current()) return;
						value = result;
						onLoad?.(result);
					},
					(reason: unknown) => {
						if (request.current() && !isAborted(reason)) error = reason;
					}
				)
				.finally(() => {
					if (!request.current()) return;
					request.finish();
					loading = false;
				});
		},
		abort() {
			latest.abort();
			loading = false;
		}
	};
}
