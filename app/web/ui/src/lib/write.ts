import { ApiError, errorMessage } from './api';
import { t } from './i18n.svelte';

// How a config write ended:
// - applied: written and reloaded;
// - saved: written, but the reload failed (the server's "saved, but ..." error, in `reason`);
// - failed: not written.
export type WriteResult =
	{ kind: 'applied' } | { kind: 'saved'; reason: ApiError } | { kind: 'failed'; reason: unknown };

// Runs a write and sorts its outcome, so a "saved, but not applied" error is not handled as a failure.
export async function runWrite(put: () => Promise<unknown>): Promise<WriteResult> {
	try {
		await put();
		return { kind: 'applied' };
	} catch (reason) {
		if (reason instanceof ApiError && reason.saved) return { kind: 'saved', reason };
		return { kind: 'failed', reason };
	}
}

// What a form's error banner says about a write that failed.
export interface WriteFailure {
	title: string;
	message: string;
}

// A write without an answer may still have been applied; only an answered failure is a plain error.
export const writeFailure = (reason: unknown): WriteFailure =>
	reason instanceof ApiError && reason.unreachable
		? { title: t('saveUncertain'), message: t('recoveryHint') }
		: { title: t('requestFailed'), message: errorMessage(reason) };
