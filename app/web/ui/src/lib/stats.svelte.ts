import { statsApi } from './api';
import { busy } from './busy.svelte';
import { createPoller } from './polling.svelte';
import { trend } from './trend.svelte';
import type { Snapshot, Summary } from './types';

const STATS_INTERVAL_MS = 1_000;
const STATS_MAX_INTERVAL_MS = 16_000;

// The rules with their hops, targets and live connections, for the statistics pages.
export const stats = createPoller<Snapshot>({
	load: (signal) => statsApi.get(signal),
	intervalMs: STATS_INTERVAL_MS,
	maxIntervalMs: STATS_MAX_INTERVAL_MS,
	onData: (snapshot) => trend.record(snapshot)
});

// The rules' totals alone, for the pages that show no more: the overview and the rule details.
export const statsSummary = createPoller<Summary>({
	load: (signal) => statsApi.summary(signal),
	intervalMs: STATS_INTERVAL_MS,
	maxIntervalMs: STATS_MAX_INTERVAL_MS,
	// While a statistics page polls snapshots too, they sample the trend: a summary would end the
	// series of its hosts, targets and connections, and sample the rules' twice.
	onData: (summary) => {
		if (!stats.active) trend.recordSummary(summary);
	}
});

// A page polling either sees the outcome of an action right away.
const refreshAll = () => Promise.all([stats.refresh(), statsSummary.refresh()]);

export async function resetStats(): Promise<void> {
	try {
		await busy.run(() => statsApi.reset());
	} finally {
		await refreshAll();
	}
}

export async function disconnectConnection(id: number): Promise<void> {
	try {
		await statsApi.disconnect(id);
	} finally {
		await refreshAll();
	}
}
