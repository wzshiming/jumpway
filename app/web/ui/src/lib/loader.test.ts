import { afterEach, describe, expect, test, vi } from 'vitest';
import { ApiError } from './api';
import { createLoader, LatestRequest } from './loader.svelte';

type Pending<T> = {
	resolve: (value: T) => void;
	reject: (error: unknown) => void;
	signal: AbortSignal;
};

function fakeFetch<T>() {
	const pending: Pending<T>[] = [];
	const fetch = vi.fn(
		(signal: AbortSignal) =>
			new Promise<T>((resolve, reject) => {
				pending.push({ resolve, reject, signal });
				signal.addEventListener('abort', () => reject(new ApiError('aborted', 'aborted', null)));
			})
	);
	return { fetch, pending };
}

const settle = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

afterEach(() => vi.restoreAllMocks());

describe('createLoader', () => {
	test('stores the result and clears loading', async () => {
		const { fetch, pending } = fakeFetch<string>();
		const onLoad = vi.fn();
		const loader = createLoader(fetch, onLoad);
		expect(loader.loading).toBe(false);
		loader.load();
		expect(loader.loading).toBe(true);
		pending[0].resolve('first');
		await settle();
		expect(loader.value).toBe('first');
		expect(onLoad).toHaveBeenCalledWith('first');
		expect(loader.loading).toBe(false);
		expect(loader.error).toBeNull();
	});

	test('a new load aborts the previous request and ignores its late answer', async () => {
		const { fetch, pending } = fakeFetch<string>();
		const onLoad = vi.fn();
		const loader = createLoader(fetch, onLoad);
		loader.load();
		loader.load();
		expect(pending[0].signal.aborted).toBe(true);
		pending[0].resolve('stale');
		await settle();
		expect(onLoad).not.toHaveBeenCalled();
		expect(loader.loading).toBe(true);
		expect(loader.error).toBeNull();
		pending[1].resolve('fresh');
		await settle();
		expect(onLoad).toHaveBeenCalledExactlyOnceWith('fresh');
		expect(loader.value).toBe('fresh');
		expect(loader.loading).toBe(false);
	});

	test('keeps a failure until the next load starts', async () => {
		const { fetch, pending } = fakeFetch<string>();
		const loader = createLoader(fetch);
		const failure = new ApiError('network', 'down', null);
		loader.load();
		pending[0].reject(failure);
		await settle();
		expect(loader.error).toBe(failure);
		expect(loader.loading).toBe(false);
		loader.load();
		expect(loader.error).toBeNull();
		expect(loader.loading).toBe(true);
	});

	test('abort cancels the request without reporting an error', async () => {
		const { fetch, pending } = fakeFetch<string>();
		const onLoad = vi.fn();
		const loader = createLoader(fetch, onLoad);
		loader.load();
		loader.abort();
		expect(pending[0].signal.aborted).toBe(true);
		expect(loader.loading).toBe(false);
		await settle();
		expect(loader.error).toBeNull();
		expect(onLoad).not.toHaveBeenCalled();
	});
});

describe('LatestRequest', () => {
	test('starting a request aborts the one before and makes it stale', () => {
		const requests = new LatestRequest();
		const first = requests.start();
		expect(first.current()).toBe(true);
		const second = requests.start();
		expect(first.signal.aborted).toBe(true);
		expect(first.current()).toBe(false);
		expect(second.signal.aborted).toBe(false);
		expect(second.current()).toBe(true);
	});

	test('abort ends the latest request', () => {
		const requests = new LatestRequest();
		const request = requests.start();
		requests.abort();
		expect(request.signal.aborted).toBe(true);
		expect(request.current()).toBe(false);
	});

	test('a finished request is no longer current, and a later abort leaves it be', () => {
		const requests = new LatestRequest();
		const request = requests.start();
		request.finish();
		expect(request.current()).toBe(false);
		requests.abort();
		expect(request.signal.aborted).toBe(false);
	});

	test('a stale request does not end the one after it', () => {
		const requests = new LatestRequest();
		const first = requests.start();
		const second = requests.start();
		first.finish();
		expect(second.current()).toBe(true);
	});
});
