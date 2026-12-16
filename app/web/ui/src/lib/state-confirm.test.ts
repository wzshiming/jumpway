import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { confirm, confirmService } from './confirm';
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

describe('confirm', () => {
	test('falls back to window.confirm until a dialog host registers', async () => {
		const native = vi.spyOn(window, 'confirm').mockReturnValue(false);
		await expect(confirm({ message: 'Delete rule "a"?' })).resolves.toBe(false);
		expect(native).toHaveBeenCalledWith('Delete rule "a"?');
		const host = vi.fn(async () => true);
		const unregister = confirmService.register(host);
		await expect(confirm({ message: 'Reset?', danger: true })).resolves.toBe(true);
		expect(host).toHaveBeenCalledWith({ message: 'Reset?', danger: true });
		unregister();
		await expect(confirm({ message: 'again' })).resolves.toBe(false);
		expect(native).toHaveBeenCalledTimes(2);
	});
});
