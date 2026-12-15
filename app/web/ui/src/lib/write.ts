import { ApiError } from './api';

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
