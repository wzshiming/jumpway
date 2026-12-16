import { describe, expect, test } from 'vitest';
import { expandedRows } from './expanded.svelte';

describe('expandedRows', () => {
	test('toggles each key on its own', () => {
		const rows = expandedRows<number>();
		expect(rows.has(1)).toBe(false);
		rows.toggle(1);
		rows.toggle(2);
		expect(rows.has(1)).toBe(true);
		expect(rows.has(2)).toBe(true);
		rows.toggle(1);
		expect(rows.has(1)).toBe(false);
		expect(rows.has(2)).toBe(true);
	});

	test('toggle works when passed around unbound', () => {
		const rows = expandedRows<string>();
		const { toggle } = rows;
		toggle('a');
		expect(rows.has('a')).toBe(true);
	});

	test('open opens a closed row and leaves an open row open', () => {
		const rows = expandedRows<string>();
		const { open } = rows;
		open('a');
		expect(rows.has('a')).toBe(true);
		open('a');
		expect(rows.has('a')).toBe(true);
		rows.toggle('a');
		expect(rows.has('a')).toBe(false);
	});
});
