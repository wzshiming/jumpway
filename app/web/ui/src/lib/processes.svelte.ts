import { processesApi } from './api';
import { createPoller } from './polling.svelte';
import type { ObservedReport, ProcessReport } from './types';

// A scan reads every process's sockets, so it runs less often than the statistics.
export const PROCESSES_INTERVAL_MS = 2_000;
export const PROCESSES_MAX_INTERVAL_MS = 16_000;

export const processes = createPoller<ProcessReport>({
	load: (signal) => processesApi.get(signal),
	intervalMs: PROCESSES_INTERVAL_MS,
	maxIntervalMs: PROCESSES_MAX_INTERVAL_MS
});

// Each load scans the sockets too, sharing the scan with the processes page.
export const observedTargets = createPoller<ObservedReport>({
	load: (signal) => processesApi.targets(signal),
	intervalMs: PROCESSES_INTERVAL_MS,
	maxIntervalMs: PROCESSES_MAX_INTERVAL_MS
});
