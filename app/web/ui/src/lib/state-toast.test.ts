import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { trend } from './trend.svelte';
import { SUCCESS_TOAST_MS, toasts } from './toast.svelte';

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

describe('toasts', () => {
	test('success toasts expire after 6 s, errors stay until dismissed', async () => {
		const ok = toasts.success('Saved and applied.');
		const bad = toasts.error('port 70000 out of range');
		expect(toasts.list.map((toast) => [toast.id, toast.kind, toast.message])).toEqual([
			[ok, 'success', 'Saved and applied.'],
			[bad, 'error', 'port 70000 out of range']
		]);
		await vi.advanceTimersByTimeAsync(SUCCESS_TOAST_MS - 1);
		expect(toasts.list).toHaveLength(2);
		await vi.advanceTimersByTimeAsync(1);
		expect(toasts.list.map((toast) => toast.id)).toEqual([bad]);
		await vi.advanceTimersByTimeAsync(60_000);
		expect(toasts.list).toHaveLength(1);
		toasts.dismiss(bad);
		expect(toasts.list).toEqual([]);
	});

	test('dismiss cancels the expiry timer and warnings are persistent', () => {
		const id = toasts.success('x');
		toasts.dismiss(id);
		expect(vi.getTimerCount()).toBe(0);
		toasts.warning('saved, but ...');
		expect(vi.getTimerCount()).toBe(0);
		toasts.clear();
		expect(toasts.list).toEqual([]);
	});
});
