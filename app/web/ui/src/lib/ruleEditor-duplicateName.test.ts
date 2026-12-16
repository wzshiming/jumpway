import { describe, expect, test } from 'vitest';
import { duplicateName } from './ruleEditor';

describe('duplicateName', () => {
	test('suggests "<name>-copy", counting up past taken names', () => {
		expect(duplicateName('office', ['office', 'mirror'])).toBe('office-copy');
		expect(duplicateName('office', ['office', 'office-copy'])).toBe('office-copy-2');
		expect(duplicateName('office', ['office', 'office-copy', 'office-copy-2'])).toBe(
			'office-copy-3'
		);
		expect(duplicateName('office', ['office', 'office-copy-2'])).toBe('office-copy');
		expect(duplicateName('office', [])).toBe('office-copy');
	});

	test('copying a copy counts from the original name instead of stacking suffixes', () => {
		expect(duplicateName('office-copy', ['office', 'office-copy'])).toBe('office-copy-2');
		expect(duplicateName('office-copy-2', ['office-copy-2'])).toBe('office-copy');
		expect(duplicateName('copy', ['copy'])).toBe('copy-copy');
		expect(duplicateName('-copy', ['-copy'])).toBe('-copy-2');
	});
});
