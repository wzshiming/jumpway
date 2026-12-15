import { describe, expect, test, vi } from 'vitest';
import { ApiError } from './api';
import { RuleList } from './ruleList.svelte';
import type { Rule } from './types';

const rule = (name: string): Rule => ({ name, listen: { host: '', port: 0 }, forward: {} });

interface Read {
	signal: AbortSignal;
	resolve: (value: Rule[] | null) => void;
	reject: (reason: unknown) => void;
}

// Every read stays open until the test answers it.
function reader() {
	const reads: Read[] = [];
	const listRules = vi.fn(
		(signal: AbortSignal) =>
			new Promise<Rule[] | null>((resolve, reject) => reads.push({ signal, resolve, reject }))
	);
	return { reads, listRules };
}

const settle = () => new Promise((done) => setTimeout(done));

describe('RuleList', () => {
	test('starts empty and idle', () => {
		const rules = new RuleList(reader().listRules);
		expect(rules.rules).toBeNull();
		expect(rules.error).toBeNull();
		expect(rules.loading).toBe(false);
		expect(rules.reading).toBe(false);
	});

	test('a read loads the rules; a null answer is an empty list', async () => {
		const { reads, listRules } = reader();
		const rules = new RuleList(listRules);
		rules.load();
		expect(rules.loading).toBe(true);
		expect(rules.reading).toBe(true);
		reads[0].resolve([rule('a')]);
		await settle();
		expect(rules.rules).toEqual([rule('a')]);
		expect(rules.loading).toBe(false);
		expect(rules.reading).toBe(false);

		rules.load();
		reads[1].resolve(null);
		await settle();
		expect(rules.rules).toEqual([]);
	});

	test('a failed read keeps the rules and holds the error until the next read', async () => {
		const { reads, listRules } = reader();
		const rules = new RuleList(listRules);
		rules.load();
		reads[0].resolve([rule('a')]);
		await settle();
		const failure = new ApiError('http', 'boom', 500);
		rules.load();
		reads[1].reject(failure);
		await settle();
		expect(rules.error).toBe(failure);
		expect(rules.rules).toEqual([rule('a')]);
		expect(rules.loading).toBe(false);
		rules.load();
		expect(rules.error).toBeNull();
	});

	test('a newer read aborts and supersedes an older one', async () => {
		const { reads, listRules } = reader();
		const rules = new RuleList(listRules);
		rules.load();
		rules.load();
		expect(reads[0].signal.aborted).toBe(true);
		expect(reads[1].signal.aborted).toBe(false);
		reads[1].resolve([rule('new')]);
		reads[0].resolve([rule('old')]);
		await settle();
		expect(rules.rules).toEqual([rule('new')]);
		expect(rules.loading).toBe(false);
	});

	test('a superseded read neither ends loading nor sets an error', async () => {
		const { reads, listRules } = reader();
		const rules = new RuleList(listRules);
		rules.load();
		rules.load();
		reads[0].reject(new ApiError('http', 'late', 500));
		await settle();
		expect(rules.error).toBeNull();
		expect(rules.loading).toBe(true);
		expect(rules.reading).toBe(true);
	});

	test('an aborted read is not an error', async () => {
		const { reads, listRules } = reader();
		const rules = new RuleList(listRules);
		rules.load();
		reads[0].reject(new ApiError('aborted', 'aborted', null));
		await settle();
		expect(rules.error).toBeNull();
		expect(rules.loading).toBe(false);
	});

	test('abort drops the open read: its answer changes nothing', async () => {
		const { reads, listRules } = reader();
		const rules = new RuleList(listRules);
		rules.load();
		rules.abort();
		expect(reads[0].signal.aborted).toBe(true);
		expect(rules.reading).toBe(false);
		expect(rules.loading).toBe(false);
		reads[0].resolve([rule('late')]);
		await settle();
		expect(rules.rules).toBeNull();
	});

	test('the rules can be replaced by the page', () => {
		const rules = new RuleList(reader().listRules);
		rules.rules = [rule('a')];
		expect(rules.rules).toEqual([rule('a')]);
	});
});
