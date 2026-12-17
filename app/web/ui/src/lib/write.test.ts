import { afterEach, describe, expect, test } from 'vitest';
import { ApiError, SAVED_PREFIX } from './api';
import { busy } from './busy.svelte';
import { i18n } from './i18n.svelte';
import { en } from './i18n/en';
import { zh } from './i18n/zh';
import { toasts } from './toast.svelte';
import { readFailure, runWrite, writeConfig, writeFailure, type WriteFailure } from './write';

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
	const read = ({ title, message }: WriteFailure) => ({ title, message });

	test('a refused write says why; one without an answer may still have been applied', () => {
		expect(read(writeFailure(new ApiError('http', 'invalid rule', 400)))).toEqual({
			title: 'The request could not be completed.',
			message: 'invalid rule'
		});
		for (const kind of ['network', 'timeout'] as const) {
			expect(writeFailure(new ApiError(kind, 'gone', null)).title).toBe(
				'The request did not complete. The change may or may not have been applied.'
			);
		}
	});

	test('a read without an answer is a plain failure: nothing was written', () => {
		expect(read(readFailure(new ApiError('network', 'gone', null)))).toEqual({
			title: 'The request could not be completed.',
			message: en.unreachable
		});
	});

	test('both are worded when read, in the language shown then', () => {
		const failure = writeFailure(new ApiError('timeout', 'gone', null));
		try {
			i18n.setLanguage('zh');
			expect(read(failure)).toEqual({ title: zh.saveUncertain, message: zh.recoveryHint });
		} finally {
			i18n.setLanguage('en');
		}
		expect(read(failure)).toEqual({ title: en.saveUncertain, message: en.recoveryHint });
	});
});
