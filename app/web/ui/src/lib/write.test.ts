import { describe, expect, test } from 'vitest';
import { ApiError, SAVED_PREFIX } from './api';
import { runWrite } from './write';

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
