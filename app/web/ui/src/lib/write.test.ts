import { afterEach, describe, expect, test } from 'vitest';
import { ApiError, SAVED_PREFIX } from './api';
import { busy } from './busy.svelte';
import { toasts } from './toast.svelte';
import { runWrite, writeConfig, writeFailure } from './write';

afterEach(() => toasts.clear());

describe('runWrite', () => {
	test('a write that succeeds is applied', async () => {
		expect(await runWrite(() => Promise.resolve(null))).toEqual({ kind: 'applied' });
	});

	test('"saved, but" is saved, not failed', async () => {
		const reason = new ApiError('http', SAVED_PREFIX + 'reload failed', 500);
		expect(await runWrite(() => Promise.reject(reason))).toEqual({ kind: 'saved', reason });
	});

	test('any other error is a failure', async () => {
		const http = new ApiError('http', 'invalid', 400);
		expect(await runWrite(() => Promise.reject(http))).toEqual({ kind: 'failed', reason: http });
		const plain = new Error(SAVED_PREFIX + 'not from the server');
		expect(await runWrite(() => Promise.reject(plain))).toEqual({ kind: 'failed', reason: plain });
	});
});

describe('writeConfig', () => {
	test('an applied write keeps the page busy meanwhile and toasts nothing', async () => {
		let during = false;
		const result = await writeConfig(async () => {
			during = busy.value;
		});
		expect(result).toEqual({ kind: 'applied' });
		expect(during).toBe(true);
		expect(busy.value).toBe(false);
		expect(toasts.list).toEqual([]);
	});

	test('a write saved but not applied is warned about', async () => {
		const message = SAVED_PREFIX + 'not applied: port in use';
		const reason = new ApiError('http', message, 500);
		expect(await writeConfig(() => Promise.reject(reason))).toEqual({ kind: 'saved', reason });
		expect(toasts.list.map((toast) => [toast.kind, toast.message])).toEqual([['warning', message]]);
	});

	test('a failed write is left to the caller, without a toast', async () => {
		const reason = new ApiError('http', 'invalid rule', 400);
		expect(await writeConfig(() => Promise.reject(reason))).toEqual({ kind: 'failed', reason });
		expect(toasts.list).toEqual([]);
	});
});

describe('writeFailure', () => {
	test('a refused write says why; one without an answer may still have been applied', () => {
		expect(writeFailure(new ApiError('http', 'invalid rule', 400))).toEqual({
			title: 'The request could not be completed.',
			message: 'invalid rule'
		});
		for (const kind of ['network', 'timeout'] as const) {
			expect(writeFailure(new ApiError(kind, 'gone', null)).title).toBe(
				'The request did not complete. The change may or may not have been applied.'
			);
		}
	});
});
