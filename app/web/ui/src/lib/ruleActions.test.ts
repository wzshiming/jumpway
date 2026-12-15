import { afterEach, describe, expect, test, vi } from 'vitest';
import { ApiError, SAVED_PREFIX } from './api';
import { i18n } from './i18n.svelte';
import {
	attemptWrite,
	ruleActions,
	withEnabled,
	type RuleActionDeps,
	type RuleActionsHost
} from './ruleActions';
import type { Rule } from './types';

afterEach(() => {
	i18n.dispose();
	localStorage.clear();
});

const UNCERTAIN = 'The request did not complete. The change may or may not have been applied.';

const rule = (fields: Partial<Rule> = {}): Rule => ({
	name: 'office',
	listen: { host: '127.0.0.1', port: 1080 },
	forward: {},
	...fields
});

// A field this page never shows, written back as the backend stores it.
const KEPT = { host: 'example.com', port: 443 };

const savedError = () => new ApiError('http', SAVED_PREFIX + 'reload failed', 500);
const unreachableError = () => new ApiError('network', 'offline', null);
const refusedError = () => new ApiError('http', 'invalid rule', 400);
const abortedError = () => new ApiError('aborted', 'aborted', null);

function setup(overrides: Partial<RuleActionDeps['api']> = {}, answer = true) {
	const scope = new AbortController();
	const calls: string[] = [];
	const host: RuleActionsHost = {
		signal: scope.signal,
		pending: new Set<string>(),
		adopt: vi.fn((stored: Rule) => calls.push('adopt ' + JSON.stringify(stored))),
		forget: vi.fn((name: string) => calls.push('forget ' + name)),
		reload: vi.fn(() => calls.push('reload'))
	};
	const deps = {
		api: {
			getRule: vi.fn(async () => rule({ disabled: true, forward: KEPT })),
			updateRule: vi.fn(async () => null),
			deleteRule: vi.fn(async () => null),
			...overrides
		},
		busy: <T>(task: () => Promise<T>) => {
			calls.push('busy');
			return task();
		},
		toasts: {
			success: (message: string) => calls.push('success ' + message),
			warning: (message: string) => calls.push('warning ' + message),
			error: (message: string) => calls.push('error ' + message)
		},
		confirm: vi.fn(async () => answer)
	} satisfies RuleActionDeps;
	return { scope, calls, host, deps, actions: ruleActions(host, deps) };
}

describe('withEnabled', () => {
	test('enabling drops the flag, disabling sets it, other fields stay', () => {
		const stored = rule({ disabled: true, forward: KEPT });
		expect(withEnabled(stored, true)).toEqual(rule({ forward: KEPT }));
		expect('disabled' in withEnabled(stored, true)).toBe(false);
		expect(withEnabled(rule(), false)).toEqual(rule({ disabled: true }));
		// The stored rule itself is not changed.
		expect(stored.disabled).toBe(true);
	});
});

describe('attemptWrite', () => {
	const deps = () => ({
		busy: <T>(task: () => Promise<T>) => task(),
		toasts: { success: vi.fn(), warning: vi.fn(), error: vi.fn() }
	});

	test('a write that lands is applied, without a toast', async () => {
		const own = deps();
		expect(await attemptWrite(async () => null, own)).toBe('applied');
		expect(own.toasts.warning).not.toHaveBeenCalled();
		expect(own.toasts.error).not.toHaveBeenCalled();
	});

	test('saved and unreachable are warnings; any other failure is an error', async () => {
		const own = deps();
		expect(await attemptWrite(() => Promise.reject(savedError()), own)).toBe('saved');
		expect(own.toasts.warning).toHaveBeenLastCalledWith('saved, but reload failed');
		expect(await attemptWrite(() => Promise.reject(unreachableError()), own)).toBe('unreachable');
		expect(own.toasts.warning).toHaveBeenLastCalledWith(UNCERTAIN);
		expect(await attemptWrite(() => Promise.reject(refusedError()), own)).toBe('failed');
		expect(own.toasts.error).toHaveBeenLastCalledWith('invalid rule');
		expect(await attemptWrite(() => Promise.reject(new Error('boom')), own)).toBe('failed');
		expect(own.toasts.error).toHaveBeenLastCalledWith('boom');
		expect(own.toasts.warning).toHaveBeenCalledTimes(2);
	});

	test('the write runs inside busy', async () => {
		const ran: unknown[] = [];
		const busy = <T>(task: () => Promise<T>) => {
			ran.push(task);
			return task();
		};
		const write = vi.fn(async () => null);
		await attemptWrite(write, { busy, toasts: deps().toasts });
		expect(ran).toEqual([write]);
		expect(write).toHaveBeenCalledTimes(1);
	});
});

describe('setEnabled', () => {
	test('re-reads the rule, writes it back with the switch changed, adopts it and says so', async () => {
		const { actions, deps, host, calls } = setup();
		await actions.setEnabled('office', true);
		expect(deps.api.getRule).toHaveBeenCalledWith('office', host.signal);
		const written = rule({ forward: KEPT });
		expect(deps.api.updateRule).toHaveBeenCalledWith('office', written);
		expect(calls).toEqual([
			'busy',
			'adopt ' + JSON.stringify(written),
			'success Saved and applied.'
		]);
		expect(host.pending.size).toBe(0);
	});

	test('a saved-but-not-applied write is adopted with a warning and no success', async () => {
		const { actions, calls } = setup({ updateRule: vi.fn(() => Promise.reject(savedError())) });
		await actions.setEnabled('office', false);
		expect(calls).toEqual([
			'busy',
			'warning saved, but reload failed',
			'adopt ' + JSON.stringify(rule({ disabled: true, forward: KEPT }))
		]);
	});

	test('a lost answer re-reads the stored rule and adopts that; a failing re-read keeps the state', async () => {
		const stored = rule({ disabled: true });
		const getRule = vi.fn().mockResolvedValueOnce(rule()).mockResolvedValueOnce(stored);
		const first = setup({ getRule, updateRule: vi.fn(() => Promise.reject(unreachableError())) });
		await first.actions.setEnabled('office', false);
		expect(getRule).toHaveBeenCalledTimes(2);
		expect(first.calls).toEqual([
			'busy',
			'warning ' + UNCERTAIN,
			'adopt ' + JSON.stringify(stored)
		]);

		const failing = vi.fn().mockResolvedValueOnce(rule()).mockRejectedValueOnce(unreachableError());
		const second = setup({
			getRule: failing,
			updateRule: vi.fn(() => Promise.reject(unreachableError()))
		});
		await second.actions.setEnabled('office', false);
		expect(second.calls).toEqual(['busy', 'warning ' + UNCERTAIN]);
		expect(second.host.pending.size).toBe(0);
	});

	test('a refused write is an error and nothing is adopted', async () => {
		const { actions, calls } = setup({ updateRule: vi.fn(() => Promise.reject(refusedError())) });
		await actions.setEnabled('office', true);
		expect(calls).toEqual(['busy', 'error invalid rule']);
	});

	test('a failing re-read is an error and nothing is written; an aborted one is silent', async () => {
		const failed = setup({ getRule: vi.fn(() => Promise.reject(refusedError())) });
		await failed.actions.setEnabled('office', true);
		expect(failed.calls).toEqual(['error invalid rule']);
		expect(failed.deps.api.updateRule).not.toHaveBeenCalled();

		const aborted = setup({ getRule: vi.fn(() => Promise.reject(abortedError())) });
		await aborted.actions.setEnabled('office', true);
		expect(aborted.calls).toEqual([]);
	});

	test('once the page is left, a re-read that still answers writes nothing', async () => {
		let resolve!: (value: Rule) => void;
		const { actions, deps, scope, calls } = setup({
			getRule: vi.fn(() => new Promise<Rule>((done) => (resolve = done)))
		});
		const running = actions.setEnabled('office', true);
		scope.abort();
		resolve(rule());
		await running;
		expect(deps.api.updateRule).not.toHaveBeenCalled();
		expect(calls).toEqual([]);
	});

	test('a second action on the same name waits for nothing and does nothing', async () => {
		let resolve!: (value: Rule) => void;
		const { actions, deps, host } = setup({
			getRule: vi.fn(() => new Promise<Rule>((done) => (resolve = done)))
		});
		const first = actions.setEnabled('office', true);
		expect(host.pending.has('office')).toBe(true);
		await actions.setEnabled('office', false);
		await actions.remove('office');
		expect(deps.confirm).not.toHaveBeenCalled();
		resolve(rule());
		await first;
		expect(deps.api.getRule).toHaveBeenCalledTimes(1);
		expect(deps.api.updateRule).toHaveBeenCalledTimes(1);
		expect(host.pending.size).toBe(0);
	});
});

describe('remove', () => {
	test('asks by name, deletes, says so and drops the rule from the page', async () => {
		const { actions, deps, calls } = setup();
		await actions.remove('office');
		expect(deps.confirm).toHaveBeenCalledWith({
			message: 'Delete rule "office"?',
			confirmLabel: 'Delete',
			danger: true
		});
		expect(deps.api.deleteRule).toHaveBeenCalledWith('office');
		expect(calls).toEqual(['busy', 'success Rule deleted.', 'forget office']);
	});

	test('Cancel sends nothing', async () => {
		const { actions, deps, calls } = setup({}, false);
		await actions.remove('office');
		expect(deps.api.deleteRule).not.toHaveBeenCalled();
		expect(calls).toEqual([]);
	});

	test('a page left while the question was open deletes nothing', async () => {
		let answer!: (value: boolean) => void;
		const { actions, deps, scope } = setup();
		deps.confirm.mockImplementationOnce(() => new Promise<boolean>((done) => (answer = done)));
		const running = actions.remove('office');
		await Promise.resolve();
		scope.abort();
		answer(true);
		await running;
		expect(deps.api.deleteRule).not.toHaveBeenCalled();
	});

	test('saved-but-not-applied warns and still drops the rule', async () => {
		const { actions, calls } = setup({ deleteRule: vi.fn(() => Promise.reject(savedError())) });
		await actions.remove('office');
		expect(calls).toEqual(['busy', 'warning saved, but reload failed', 'forget office']);
	});

	test('a lost answer warns and reads the list again; a refused delete is an error', async () => {
		const lost = setup({ deleteRule: vi.fn(() => Promise.reject(unreachableError())) });
		await lost.actions.remove('office');
		expect(lost.calls).toEqual(['busy', 'warning ' + UNCERTAIN, 'reload']);

		const refused = setup({ deleteRule: vi.fn(() => Promise.reject(refusedError())) });
		await refused.actions.remove('office');
		expect(refused.calls).toEqual(['busy', 'error invalid rule']);
	});

	test('once the page is left, a delete that lands touches nothing on it', async () => {
		let resolve!: (value: null) => void;
		const { actions, scope, calls } = setup({
			deleteRule: vi.fn(() => new Promise<null>((done) => (resolve = done)))
		});
		const running = actions.remove('office');
		await vi.waitFor(() => expect(calls).toContain('busy'));
		scope.abort();
		resolve(null);
		await running;
		expect(calls).toEqual(['busy', 'success Rule deleted.']);
	});

	test('once the page is left, a lost answer does not read the list again', async () => {
		let reject!: (reason: unknown) => void;
		const { actions, scope, calls } = setup({
			deleteRule: vi.fn(() => new Promise<null>((_, fail) => (reject = fail)))
		});
		const running = actions.remove('office');
		await vi.waitFor(() => expect(calls).toContain('busy'));
		scope.abort();
		reject(unreachableError());
		await running;
		expect(calls).toEqual(['busy', 'warning ' + UNCERTAIN]);
	});
});
