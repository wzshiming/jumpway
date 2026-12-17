import { aggregateHosts } from './hosts';
import { aggregateTargetHosts } from './targets';
import { list } from './list';
import type { RuleStats, RuleSummary, Snapshot, Stats, Summary } from './types';

export interface RateSample {
	up: number;
	down: number;
}

// Ring capacity: about a minute at the stats poller's cadence.
export const TREND_SAMPLES = 60;
// A longer silence between accepted snapshots (hidden page, outage) restarts the series.
export const TREND_GAP_MS = 10_000;
// A refresh right after a tick is not a new sample.
export const TREND_MIN_STEP_MS = 500;
// Key of the aggregate series; rule names are never empty.
export const TREND_TOTAL = '';

interface HostTrend {
	samples: readonly RateSample[];
	endpoints: ReadonlyMap<string, readonly RateSample[]>;
}

export interface TrendState {
	readonly since: string | null;
	readonly lastAt: number | null;
	readonly series: ReadonlyMap<string, readonly RateSample[]>;
	readonly hosts: ReadonlyMap<string, HostTrend>;
	// Target hosts, their endpoints keyed by network + '\n' + address.
	readonly targets: ReadonlyMap<string, HostTrend>;
	readonly connections: ReadonlyMap<number, readonly RateSample[]>;
}

export const EMPTY_TREND: TrendState = {
	since: null,
	lastAt: null,
	series: new Map(),
	hosts: new Map(),
	targets: new Map(),
	connections: new Map()
};

const finite = (value: number) => (Number.isFinite(value) ? value : 0);

const sample = (stats: Stats): RateSample => ({
	up: finite(stats.rate_up),
	down: finite(stats.rate_down)
});

function append(samples: readonly RateSample[] | undefined, next: RateSample): RateSample[] {
	const all = samples ? [...samples, next] : [next];
	return all.length > TREND_SAMPLES ? all.slice(all.length - TREND_SAMPLES) : all;
}

// One more sample of each host's rate and of each of its endpoints'.
function recordHosts<E extends { stats: Stats }>(
	previous: ReadonlyMap<string, HostTrend>,
	hosts: readonly { host: string; stats: Stats; endpoints: readonly E[] }[],
	keyOf: (endpoint: E) => string
): Map<string, HostTrend> {
	const next = new Map<string, HostTrend>();
	for (const host of hosts) {
		const before = previous.get(host.host);
		const endpoints = new Map<string, readonly RateSample[]>();
		for (const endpoint of host.endpoints) {
			const key = keyOf(endpoint);
			endpoints.set(key, append(before?.endpoints.get(key), sample(endpoint.stats)));
		}
		next.set(host.host, { samples: append(before?.samples, sample(host.stats)), endpoints });
	}
	return next;
}

// Copy-on-write; a new `since` (stats reset) always records, so the old series vanish at once.
export function recordTrend(state: TrendState, snapshot: Snapshot, now: number): TrendState {
	return record(state, snapshot.since, list(snapshot.rules), list(snapshot.rules), now);
}

// A summary samples the rules alone: the series of hosts, targets and connections end, as no page
// that polls only summaries shows them, and they would resume after a gap.
export function recordSummaryTrend(state: TrendState, summary: Summary, now: number): TrendState {
	return record(state, summary.since, list(summary.rules), [], now);
}

function record(
	state: TrendState,
	since: string,
	rules: readonly RuleSummary[],
	detail: RuleStats[],
	now: number
): TrendState {
	const elapsed = state.lastAt === null ? Infinity : now - state.lastAt;
	const restart = since !== state.since || elapsed > TREND_GAP_MS;
	if (!restart && elapsed < TREND_MIN_STEP_MS) return state;
	const previous = restart ? EMPTY_TREND : state;
	const series = new Map<string, readonly RateSample[]>();
	const total: RateSample = { up: 0, down: 0 };
	for (const rule of rules) {
		const current = sample(rule.stats);
		series.set(rule.name, append(previous.series.get(rule.name), current));
		total.up += current.up;
		total.down += current.down;
	}
	series.set(TREND_TOTAL, append(previous.series.get(TREND_TOTAL), total));
	const connections = new Map<number, readonly RateSample[]>();
	for (const rule of detail) {
		// Connection ids come from one registry-wide counter, so they are unique across rules.
		for (const { id, stats } of list(rule.connections)) {
			connections.set(id, append(previous.connections.get(id), sample(stats)));
		}
	}
	const hosts = recordHosts(
		previous.hosts,
		aggregateHosts(detail),
		(endpoint) => endpoint.endpoint
	);
	const targets = recordHosts(
		previous.targets,
		aggregateTargetHosts(detail),
		(endpoint) => endpoint.key
	);
	return { since, lastAt: now, series, hosts, targets, connections };
}
