import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { fakeLoader, setVisibility, tick } from '../test/libHarness';
import { ApiError } from './api';
import { busy } from './busy.svelte';
import { createPoller, type Poller } from './polling.svelte';
import { trend } from './trend.svelte';
import { toasts } from './toast.svelte';

beforeEach(() => {
	vi.useFakeTimers();
});

afterEach(() => {
	delete (document as { visibilityState?: unknown }).visibilityState;
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
	toasts.clear();
	trend.reset();
	localStorage.clear();
});

describe('createPoller', () => {
	test('loads on first subscribe, repeats every interval and stops with the last subscriber', async () => {
		const { load, pending } = fakeLoader<number>();
		const poller = createPoller({ load, intervalMs: 1000 });
		expect(poller.active).toBe(false);
		const unsubscribe = poller.subscribe();
		const other = poller.subscribe();
		expect(load).toHaveBeenCalledTimes(1);
		expect(poller.loading).toBe(true);
		pending[0].resolve(1);
		await tick();
		expect(poller.data).toBe(1);
		expect(poller.loading).toBe(false);
		await vi.advanceTimersByTimeAsync(999);
		expect(load).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1);
		expect(load).toHaveBeenCalledTimes(2);
		other();
		pending[1].resolve(2);
		await vi.advanceTimersByTimeAsync(1000);
		expect(load).toHaveBeenCalledTimes(3);
		unsubscribe();
		expect(pending[2].signal.aborted).toBe(true);
		expect(poller.active).toBe(false);
		await vi.advanceTimersByTimeAsync(5000);
		expect(load).toHaveBeenCalledTimes(3);
		expect(poller.data).toBe(2);
		expect(poller.error).toBeNull();
	});

	test('a response that arrives after unsubscribe is dropped', async () => {
		const { load, pending } = fakeLoader<string>();
		const poller = createPoller({ load, intervalMs: 1000 });
		const unsubscribe = poller.subscribe();
		unsubscribe();
		pending[0].resolve('late');
		await tick();
		expect(poller.data).toBeNull();
		expect(poller.loading).toBe(false);
		expect(load).toHaveBeenCalledTimes(1);
	});

	test('busy skips ticks without aborting an in-flight request and resumes afterwards', async () => {
		const { load, pending } = fakeLoader<number>();
		const poller = createPoller({ load, intervalMs: 1000 });
		const unsubscribe = poller.subscribe();
		let release!: () => void;
		const task = busy.run(() => new Promise<void>((resolve) => (release = resolve)));
		await vi.advanceTimersByTimeAsync(1000);
		expect(pending[0].signal.aborted).toBe(false);
		pending[0].resolve(7);
		await tick();
		expect(poller.data).toBe(7);
		await vi.advanceTimersByTimeAsync(3000);
		expect(load).toHaveBeenCalledTimes(1);
		release();
		await task;
		await vi.advanceTimersByTimeAsync(1000);
		expect(load).toHaveBeenCalledTimes(2);
		unsubscribe();
	});

	test('hiding the document aborts the request and pauses; showing it refreshes at once', async () => {
		const { load, pending } = fakeLoader<number>();
		const poller = createPoller({ load, intervalMs: 1000 });
		const unsubscribe = poller.subscribe();
		setVisibility('hidden');
		expect(pending[0].signal.aborted).toBe(true);
		await vi.advanceTimersByTimeAsync(5000);
		expect(load).toHaveBeenCalledTimes(1);
		expect(poller.error).toBeNull();
		setVisibility('visible');
		expect(load).toHaveBeenCalledTimes(2);
		pending[1].resolve(3);
		await vi.advanceTimersByTimeAsync(1000);
		expect(load).toHaveBeenCalledTimes(3);
		unsubscribe();
	});

	test('never overlaps requests: a slow response delays the next tick', async () => {
		const { load, pending } = fakeLoader<number>();
		const poller = createPoller({ load, intervalMs: 1000 });
		const unsubscribe = poller.subscribe();
		await vi.advanceTimersByTimeAsync(3500);
		expect(load).toHaveBeenCalledTimes(1);
		pending[0].resolve(1);
		await tick();
		expect(load).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1000);
		expect(load).toHaveBeenCalledTimes(2);
		unsubscribe();
	});

	test('errors are exposed, keep the last data and clear on the next success', async () => {
		const { load, pending } = fakeLoader<number>();
		const poller = createPoller({ load, intervalMs: 1000 });
		const unsubscribe = poller.subscribe();
		pending[0].resolve(1);
		await vi.advanceTimersByTimeAsync(1000);
		const failure = new ApiError('network', 'Failed to fetch', null);
		pending[1].reject(failure);
		await tick();
		expect(poller.error).toBe(failure);
		expect(poller.data).toBe(1);
		await vi.advanceTimersByTimeAsync(1000);
		pending[2].resolve(2);
		await tick();
		expect(poller.error).toBeNull();
		expect(poller.data).toBe(2);
		unsubscribe();
	});

	test('refresh waits for the in-flight request, then fetches again and returns the fresh value', async () => {
		const { load, pending } = fakeLoader<number>();
		const poller = createPoller({ load, intervalMs: 1000 });
		const unsubscribe = poller.subscribe();
		const refreshed = poller.refresh();
		await tick();
		expect(load).toHaveBeenCalledTimes(1);
		pending[0].resolve(1);
		await tick();
		expect(load).toHaveBeenCalledTimes(2);
		pending[1].resolve(2);
		await expect(refreshed).resolves.toBe(2);
		expect(poller.data).toBe(2);

		const failing = poller.refresh();
		await tick();
		pending[2].reject(new ApiError('http', 'boom', 500));
		await expect(failing).resolves.toBeNull();
		expect(poller.error).toMatchObject({ message: 'boom' });
		unsubscribe();
	});

	test('a refresh queued behind an in-flight request is dropped once the last subscriber leaves', async () => {
		const { load, pending } = fakeLoader<number>();
		const poller = createPoller({ load, intervalMs: 1000 });
		const unsubscribe = poller.subscribe();
		const refreshed = poller.refresh();
		await tick();
		expect(load).toHaveBeenCalledTimes(1);
		unsubscribe();
		await tick();
		expect(load).toHaveBeenCalledTimes(1);
		await expect(refreshed).resolves.toBeNull();
		pending[0].resolve(1);
		await tick();
		expect(poller.data).toBeNull();
		expect(poller.loading).toBe(false);
	});

	test('a refresh queued behind an in-flight request is dropped while the document is hidden', async () => {
		const { load, pending } = fakeLoader<number>();
		const poller = createPoller({ load, intervalMs: 1000 });
		const unsubscribe = poller.subscribe();
		const refreshed = poller.refresh();
		await tick();
		setVisibility('hidden');
		await tick();
		expect(load).toHaveBeenCalledTimes(1);
		await expect(refreshed).resolves.toBeNull();
		expect(pending[0].signal.aborted).toBe(true);
		expect(poller.data).toBeNull();
		setVisibility('visible');
		expect(load).toHaveBeenCalledTimes(2);
		unsubscribe();
	});

	test('a refresh queued behind an in-flight request is skipped while busy; polling resumes later', async () => {
		const { load, pending } = fakeLoader<number>();
		const poller = createPoller({ load, intervalMs: 1000 });
		const unsubscribe = poller.subscribe();
		const refreshed = poller.refresh();
		await tick();
		let release!: () => void;
		const task = busy.run(() => new Promise<void>((resolve) => (release = resolve)));
		pending[0].resolve(1);
		await tick();
		expect(load).toHaveBeenCalledTimes(1);
		await expect(refreshed).resolves.toBeNull();
		expect(poller.data).toBe(1);
		release();
		await task;
		await vi.advanceTimersByTimeAsync(1000);
		expect(load).toHaveBeenCalledTimes(2);
		unsubscribe();
	});

	test('refresh without subscribers or while busy does not load', async () => {
		const { load } = fakeLoader<number>();
		const poller = createPoller({ load, intervalMs: 1000 });
		await expect(poller.refresh()).resolves.toBeNull();
		expect(load).not.toHaveBeenCalled();
		expect(poller.loading).toBe(false);
		const unsubscribe = poller.subscribe();
		expect(load).toHaveBeenCalledTimes(1);
		let release!: () => void;
		const task = busy.run(() => new Promise<void>((resolve) => (release = resolve)));
		await expect(poller.refresh()).resolves.toBeNull();
		expect(load).toHaveBeenCalledTimes(1);
		release();
		await task;
		unsubscribe();
	});

	test('numbers every load and tags data with the load that produced it; dropped and failed loads leave the tag alone', async () => {
		const { load, pending } = fakeLoader<number>();
		const poller = createPoller({ load, intervalMs: 1000 });
		expect(poller.requested).toBe(0);
		expect(poller.answered).toBe(0);
		const unsubscribe = poller.subscribe();
		expect(poller.requested).toBe(1);
		expect(poller.answered).toBe(0);
		pending[0].resolve(1);
		await tick();
		expect(poller.answered).toBe(1);
		await vi.advanceTimersByTimeAsync(1000);
		expect(poller.requested).toBe(2);
		pending[1].reject(new ApiError('network', 'Failed to fetch', null));
		await tick();
		expect(poller.answered).toBe(1);
		await vi.advanceTimersByTimeAsync(1000);
		expect(poller.requested).toBe(3);
		setVisibility('hidden');
		pending[2].resolve(3);
		await tick();
		expect(poller.answered).toBe(1);
		expect(poller.data).toBe(1);
		setVisibility('visible');
		expect(poller.requested).toBe(4);
		// A refresh is a load like any other: what it returns is what `answered` then points at.
		const refreshed = poller.refresh();
		pending[3].resolve(4);
		await tick();
		expect(poller.answered).toBe(4);
		expect(poller.requested).toBe(5);
		pending[4].resolve(5);
		await expect(refreshed).resolves.toBe(5);
		expect(poller.answered).toBe(5);
		unsubscribe();
	});

	test('onData sees every accepted answer once, in order, from polls and refreshes but not from failures', async () => {
		const { load, pending } = fakeLoader<number>();
		const onData = vi.fn();
		const poller = createPoller({ load, intervalMs: 1000, onData });
		const unsubscribe = poller.subscribe();
		expect(onData).not.toHaveBeenCalled();
		pending[0].resolve(1);
		await tick();
		expect(onData.mock.calls).toEqual([[1]]);
		expect(poller.data).toBe(1);
		await vi.advanceTimersByTimeAsync(1000);
		pending[1].reject(new ApiError('network', 'Failed to fetch', null));
		await tick();
		expect(onData).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1000);
		pending[2].resolve(3);
		await tick();
		expect(onData.mock.calls).toEqual([[1], [3]]);
		const refreshed = poller.refresh();
		pending[3].resolve(4);
		await expect(refreshed).resolves.toBe(4);
		expect(onData.mock.calls).toEqual([[1], [3], [4]]);
		expect(poller.data).toBe(4);
		unsubscribe();
	});

	test('onData is not called for answers dropped after unsubscribe or while hidden', async () => {
		const { load, pending } = fakeLoader<string>();
		const onData = vi.fn();
		const poller = createPoller({ load, intervalMs: 1000, onData });
		poller.subscribe()();
		expect(pending[0].signal.aborted).toBe(true);
		pending[0].resolve('late');
		await tick();
		expect(onData).not.toHaveBeenCalled();
		const unsubscribe = poller.subscribe();
		setVisibility('hidden');
		expect(pending[1].signal.aborted).toBe(true);
		pending[1].resolve('hidden');
		await tick();
		expect(onData).not.toHaveBeenCalled();
		expect(poller.data).toBeNull();
		setVisibility('visible');
		pending[2].resolve('shown');
		await tick();
		expect(onData.mock.calls).toEqual([['shown']]);
		unsubscribe();
	});

	describe('backoff', () => {
		const failure = new ApiError('network', 'Failed to fetch', null);

		// Fails the load under way and checks that the next one starts exactly `wait` ms later.
		async function failThenWait(
			poller: Poller<number>,
			fake: ReturnType<typeof fakeLoader<number>>,
			wait: number
		) {
			const started = fake.load.mock.calls.length;
			fake.pending[started - 1].reject(failure);
			await tick();
			expect(poller.error).toBe(failure);
			await vi.advanceTimersByTimeAsync(wait - 1);
			expect(fake.load).toHaveBeenCalledTimes(started);
			await vi.advanceTimersByTimeAsync(1);
			expect(fake.load).toHaveBeenCalledTimes(started + 1);
		}

		test('consecutive failures double the delay up to maxIntervalMs', async () => {
			const fake = fakeLoader<number>();
			const poller = createPoller({ load: fake.load, intervalMs: 1000, maxIntervalMs: 16_000 });
			const unsubscribe = poller.subscribe();
			for (const [index, wait] of [2000, 4000, 8000, 16_000, 16_000].entries()) {
				await failThenWait(poller, fake, wait);
				expect(poller.failures).toBe(index + 1);
			}
			unsubscribe();
		});

		test('a success resets the delay to intervalMs', async () => {
			const fake = fakeLoader<number>();
			const poller = createPoller({ load: fake.load, intervalMs: 1000, maxIntervalMs: 16_000 });
			const unsubscribe = poller.subscribe();
			await failThenWait(poller, fake, 2000);
			await failThenWait(poller, fake, 4000);
			expect(poller.failures).toBe(2);
			fake.pending[2].resolve(1);
			await tick();
			expect(poller.failures).toBe(0);
			expect(poller.error).toBeNull();
			await vi.advanceTimersByTimeAsync(999);
			expect(fake.load).toHaveBeenCalledTimes(3);
			await vi.advanceTimersByTimeAsync(1);
			expect(fake.load).toHaveBeenCalledTimes(4);
			unsubscribe();
		});

		test('refresh loads at once and restarts the backoff from its own outcome', async () => {
			const fake = fakeLoader<number>();
			const poller = createPoller({ load: fake.load, intervalMs: 1000, maxIntervalMs: 16_000 });
			const unsubscribe = poller.subscribe();
			await failThenWait(poller, fake, 2000);
			await failThenWait(poller, fake, 4000);
			fake.pending[2].reject(failure);
			await tick();
			expect(poller.failures).toBe(3);
			const refreshed = poller.refresh();
			expect(fake.load).toHaveBeenCalledTimes(4);
			expect(poller.failures).toBe(0);
			fake.pending[3].reject(failure);
			await expect(refreshed).resolves.toBeNull();
			expect(poller.failures).toBe(1);
			// One failure since the retry: the next poll is 2 s away, not 16 s.
			await vi.advanceTimersByTimeAsync(1999);
			expect(fake.load).toHaveBeenCalledTimes(4);
			await vi.advanceTimersByTimeAsync(1);
			expect(fake.load).toHaveBeenCalledTimes(5);
			unsubscribe();
		});

		test('with refreshOnFocus, the window getting the focus back loads at once, unless a load is open', async () => {
			const fake = fakeLoader<number>();
			const poller = createPoller({ load: fake.load, intervalMs: 5000, refreshOnFocus: true });
			const unsubscribe = poller.subscribe();
			expect(fake.load).toHaveBeenCalledTimes(1);
			window.dispatchEvent(new Event('focus'));
			expect(fake.load).toHaveBeenCalledTimes(1);
			fake.pending[0].resolve(1);
			await tick();
			window.dispatchEvent(new Event('focus'));
			expect(fake.load).toHaveBeenCalledTimes(2);
			fake.pending[1].resolve(2);
			await tick();
			expect(poller.data).toBe(2);
			unsubscribe();
			window.dispatchEvent(new Event('focus'));
			expect(fake.load).toHaveBeenCalledTimes(2);
		});

		test('without refreshOnFocus, the focus waits for the next tick', async () => {
			const fake = fakeLoader<number>();
			const poller = createPoller({ load: fake.load, intervalMs: 5000 });
			const unsubscribe = poller.subscribe();
			fake.pending[0].resolve(1);
			await tick();
			window.dispatchEvent(new Event('focus'));
			expect(fake.load).toHaveBeenCalledTimes(1);
			unsubscribe();
		});

		test('showing the document again restarts the backoff', async () => {
			const fake = fakeLoader<number>();
			const poller = createPoller({ load: fake.load, intervalMs: 1000, maxIntervalMs: 4000 });
			const unsubscribe = poller.subscribe();
			await failThenWait(poller, fake, 2000);
			await failThenWait(poller, fake, 4000);
			fake.pending[2].reject(failure);
			await tick();
			expect(poller.failures).toBe(3);
			setVisibility('hidden');
			await vi.advanceTimersByTimeAsync(10_000);
			expect(fake.load).toHaveBeenCalledTimes(3);
			setVisibility('visible');
			expect(fake.load).toHaveBeenCalledTimes(4);
			expect(poller.failures).toBe(0);
			await failThenWait(poller, fake, 2000);
			expect(poller.failures).toBe(1);
			unsubscribe();
		});

		test('without maxIntervalMs failures keep the fixed cadence', async () => {
			const fake = fakeLoader<number>();
			const poller = createPoller({ load: fake.load, intervalMs: 1000 });
			const unsubscribe = poller.subscribe();
			for (let index = 0; index < 3; index++) {
				await failThenWait(poller, fake, 1000);
				expect(poller.failures).toBe(index + 1);
			}
			unsubscribe();
		});

		test('an aborted load is not a failure', async () => {
			const fake = fakeLoader<number>();
			const poller = createPoller({ load: fake.load, intervalMs: 1000, maxIntervalMs: 16_000 });
			const unsubscribe = poller.subscribe();
			fake.pending[0].reject(new ApiError('aborted', 'aborted', null));
			await tick();
			expect(poller.failures).toBe(0);
			expect(poller.error).toBeNull();
			await vi.advanceTimersByTimeAsync(999);
			expect(fake.load).toHaveBeenCalledTimes(1);
			await vi.advanceTimersByTimeAsync(1);
			expect(fake.load).toHaveBeenCalledTimes(2);
			unsubscribe();
		});
	});
});
