import { afterEach, describe, expect, test } from 'vitest';
import { ApiError, SAVED_PREFIX } from './api';
import { busy } from './busy.svelte';
import { commit, LatestRequest } from './ruleEditorPage.svelte';
import { toasts } from './toast.svelte';

afterEach(() => toasts.clear());

describe('LatestRequest', () => {
	test('starting a request aborts the one before and makes it stale', () => {
		const requests = new LatestRequest();
		const first = requests.start();
		expect(first.current()).toBe(true);
		const second = requests.start();
		expect(first.signal.aborted).toBe(true);
		expect(first.current()).toBe(false);
		expect(second.signal.aborted).toBe(false);
		expect(second.current()).toBe(true);
	});

	test('abort ends the latest request', () => {
		const requests = new LatestRequest();
		const request = requests.start();
		requests.abort();
		expect(request.signal.aborted).toBe(true);
		expect(request.current()).toBe(false);
	});

	test('a finished request is no longer current, and a later abort leaves it be', () => {
		const requests = new LatestRequest();
		const request = requests.start();
		request.finish();
		expect(request.current()).toBe(false);
		requests.abort();
		expect(request.signal.aborted).toBe(false);
	});

	test('a stale request does not end the one after it', () => {
		const requests = new LatestRequest();
		const first = requests.start();
		const second = requests.start();
		first.finish();
		expect(second.current()).toBe(true);
	});
});

describe('commit', () => {
	test('resolves true once the change is applied, busy meanwhile', async () => {
		let during = false;
		const applied = await commit(async () => {
			during = busy.value;
		});
		expect(applied).toBe(true);
		expect(during).toBe(true);
		expect(busy.value).toBe(false);
		expect(toasts.list).toEqual([]);
	});

	test('resolves false and warns when the change is saved but not applied', async () => {
		const message = SAVED_PREFIX + 'not applied: port in use';
		const applied = await commit(() => Promise.reject(new ApiError('http', message, 500)));
		expect(applied).toBe(false);
		expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([['warning', message]]);
	});

	test('rejects with any other failure, without a toast', async () => {
		const failure = new ApiError('http', 'invalid rule', 400);
		await expect(commit(() => Promise.reject(failure))).rejects.toBe(failure);
		await expect(commit(() => Promise.reject(new Error('boom')))).rejects.toThrow('boom');
		expect(toasts.list).toEqual([]);
	});
});
