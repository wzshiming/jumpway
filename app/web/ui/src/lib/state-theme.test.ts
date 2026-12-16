import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { THEME_STORAGE_KEY, theme } from './theme.svelte';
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

describe('theme', () => {
	function fakeMatchMedia(matches: boolean) {
		const listeners = new Set<(event: { matches: boolean }) => void>();
		const query = {
			matches,
			media: '(prefers-color-scheme: dark)',
			addEventListener: (_: string, listener: (event: { matches: boolean }) => void) =>
				listeners.add(listener),
			removeEventListener: (_: string, listener: (event: { matches: boolean }) => void) =>
				listeners.delete(listener)
		};
		vi.stubGlobal(
			'matchMedia',
			vi.fn(() => query)
		);
		return {
			listeners,
			set(next: boolean) {
				query.matches = next;
				listeners.forEach((listener) => listener({ matches: next }));
			}
		};
	}

	test('defaults to system, follows the media query and persists explicit choices', () => {
		const media = fakeMatchMedia(true);
		const dispose = theme.init();
		expect(theme.value).toBe('system');
		expect(theme.resolved).toBe('dark');
		expect(document.documentElement.dataset.theme).toBe('dark');
		media.set(false);
		expect(document.documentElement.dataset.theme).toBe('light');
		theme.set('dark');
		expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark');
		media.set(true);
		media.set(false);
		expect(theme.resolved).toBe('dark');
		expect(document.documentElement.dataset.theme).toBe('dark');
		dispose();
		expect(media.listeners.size).toBe(0);
	});

	test('restores a stored theme, ignores junk and survives storage denial', () => {
		localStorage.setItem(THEME_STORAGE_KEY, 'light');
		fakeMatchMedia(true);
		let dispose = theme.init();
		expect(theme.value).toBe('light');
		expect(document.documentElement.dataset.theme).toBe('light');
		dispose();

		localStorage.setItem(THEME_STORAGE_KEY, 'neon');
		dispose = theme.init();
		expect(theme.value).toBe('system');
		dispose();

		vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
			throw new DOMException('denied', 'SecurityError');
		});
		dispose = theme.init();
		expect(() => theme.set('light')).not.toThrow();
		expect(theme.resolved).toBe('light');
		dispose();
	});

	test('works without matchMedia (system means light)', () => {
		vi.stubGlobal('matchMedia', undefined);
		const dispose = theme.init();
		expect(theme.resolved).toBe('light');
		dispose();
	});
});
