import { afterEach, describe, expect, test, vi } from 'vitest';
import { readStorage, writeStorage } from './storage';

afterEach(() => {
	vi.restoreAllMocks();
	localStorage.clear();
});

describe('storage', () => {
	test('reads back what was written', () => {
		expect(readStorage('jumpway.test')).toBeNull();
		writeStorage('jumpway.test', 'value');
		expect(readStorage('jumpway.test')).toBe('value');
		expect(localStorage.getItem('jumpway.test')).toBe('value');
	});

	test('denied storage reads as empty and drops writes', () => {
		vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
			throw new DOMException('denied', 'SecurityError');
		});
		vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
			throw new DOMException('denied', 'SecurityError');
		});
		expect(readStorage('jumpway.test')).toBeNull();
		expect(() => writeStorage('jumpway.test', 'value')).not.toThrow();
	});
});
