import {
	EMPTY_TREND,
	TREND_TOTAL,
	recordSummaryTrend,
	recordTrend,
	type RateSample,
	type TrendState
} from './trend';
import type { Snapshot, Summary } from './types';

const EMPTY_SAMPLES: readonly RateSample[] = Object.freeze([]);

let state = $state.raw<TrendState>(EMPTY_TREND);

export const trend = {
	record(snapshot: Snapshot, now = Date.now()) {
		state = recordTrend(state, snapshot, now);
	},
	recordSummary(summary: Summary, now = Date.now()) {
		state = recordSummaryTrend(state, summary, now);
	},
	of(name: string): readonly RateSample[] {
		return state.series.get(name) ?? EMPTY_SAMPLES;
	},
	ofHost(host: string): readonly RateSample[] {
		return state.hosts.get(host)?.samples ?? EMPTY_SAMPLES;
	},
	ofEndpoint(host: string, endpoint: string): readonly RateSample[] {
		return state.hosts.get(host)?.endpoints.get(endpoint) ?? EMPTY_SAMPLES;
	},
	ofTarget(host: string): readonly RateSample[] {
		return state.targets.get(host)?.samples ?? EMPTY_SAMPLES;
	},
	ofTargetEndpoint(host: string, key: string): readonly RateSample[] {
		return state.targets.get(host)?.endpoints.get(key) ?? EMPTY_SAMPLES;
	},
	ofConnection(id: number): readonly RateSample[] {
		return state.connections.get(id) ?? EMPTY_SAMPLES;
	},
	get total(): readonly RateSample[] {
		return state.series.get(TREND_TOTAL) ?? EMPTY_SAMPLES;
	},
	reset() {
		state = EMPTY_TREND;
	}
};
