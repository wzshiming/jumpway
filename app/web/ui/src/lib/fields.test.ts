import { expect, test } from 'vitest';
import { parsePort, readLines } from './fields';

test('parsePort accepts whole decimal numbers from 0 to 65535 only', () => {
	expect(parsePort('0')).toBe(0);
	expect(parsePort(' 1088 ')).toBe(1088);
	expect(parsePort('65535')).toBe(65535);
	for (const bad of ['', ' ', '-1', '65536', '70000', '1.5', '1e3', '0x10', '+80', 'abc']) {
		expect(parsePort(bad), bad).toBeNull();
	}
});

test('readLines trims every line and drops blank ones, keeping order and duplicates', () => {
	expect(readLines(' a.example \r\n\n  \n10.0.0.0/8\n a.example\n')).toEqual([
		'a.example',
		'10.0.0.0/8',
		'a.example'
	]);
	expect(readLines('')).toEqual([]);
});
