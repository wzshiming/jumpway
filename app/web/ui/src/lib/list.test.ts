import { describe, expect, test } from 'vitest';
import { list } from './list';

describe('list', () => {
	test('reads a missing array as empty', () => {
		expect(list(null)).toEqual([]);
		expect(list(undefined)).toEqual([]);
		const values = [1, 2];
		expect(list(values)).toBe(values);
	});
});
