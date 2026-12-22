import type { Bandwidth, Latency, Modes, ProbeVia, ProbeVias, Status } from './types';

// A way a probe can go out through, as the diagnostics pages list them: directly first, then the rules, then the nodes,
// all by JumpWay itself; then as any other process of this machine.
export interface ViaEntry {
	key: string;
	kind: 'direct' | 'rule' | 'node' | 'process';
	name: string;
	via: ProbeVia;
}

export const DIRECT_KEY = 'direct';
export const PROCESS_KEY = 'process';

export const viaKey = (via: ProbeVia): string =>
	via.rule
		? 'rule:' + via.rule
		: via.node
			? 'node:' + via.node
			: via.process
				? PROCESS_KEY
				: DIRECT_KEY;

export function viaEntries(vias: ProbeVias | null | undefined): ViaEntry[] {
	const entries: ViaEntry[] = [{ key: DIRECT_KEY, kind: 'direct', name: '', via: {} }];
	for (const rule of vias?.rules ?? []) {
		entries.push({ key: viaKey({ rule }), kind: 'rule', name: rule, via: { rule } });
	}
	for (const node of vias?.nodes ?? []) {
		entries.push({ key: viaKey({ node }), kind: 'node', name: node, via: { node } });
	}
	entries.push({ key: PROCESS_KEY, kind: 'process', name: '', via: { process: true } });
	return entries;
}

// The rule the traffic of this machine goes through: the TUN's or the TPROXY entry's, else the system proxy's.
export function activeRule(modes: Modes | null | undefined): string {
	return modes?.tun.rule || modes?.tproxy.rule || modes?.system_proxy.rule || '';
}

// What takes the traffic of the other processes of this machine to a rule. The TUN and the TPROXY entry capture all of
// it, while they run; the system proxy has the HTTP requests of the programs that follow it, and no UDP.
export interface Taker {
	mode: 'tun' | 'tproxy' | 'system_proxy';
	rule: string;
}

export function takersOf(status: Status | null | undefined): Taker[] {
	const takers: Taker[] = [];
	for (const mode of ['tun', 'tproxy'] as const) {
		const rule = status?.rules?.find((rule) => rule[mode]);
		if (rule) takers.push({ mode, rule: rule.name });
	}
	const rule = status?.modes?.system_proxy.rule;
	if (rule) takers.push({ mode: 'system_proxy', rule });
	return takers;
}

// How many probes run at once: enough to finish a long list soon, few enough not to crowd the way they measure.
export const PROBE_CONCURRENCY = 4;

// The latency of a request, the time to its first byte, which a site that sends much does not inflate; null when it
// failed.
export function latencyOf(result: Latency | null | undefined): number | null {
	if (!result || result.error) return null;
	return result.first_byte ?? result.total;
}

export type LatencyLevel = 'good' | 'fair' | 'poor' | 'failed';

// Under 300 ms feels at once, over 800 ms is a wait.
export function latencyLevel(result: Latency | null | undefined): LatencyLevel {
	const ms = latencyOf(result);
	if (ms === null) return 'failed';
	if (ms < 300) return 'good';
	if (ms < 800) return 'fair';
	return 'poor';
}

export const formatMs = (ms: number | null | undefined): string =>
	ms === null || ms === undefined ? '' : ms < 10 ? ms.toFixed(1) : Math.round(ms).toString();

// Runs work for every item, at most limit at once, in the order of items, until signal ends it.
export async function runPool<T>(
	items: readonly T[],
	limit: number,
	work: (item: T) => Promise<void>,
	signal?: AbortSignal
): Promise<void> {
	let next = 0;
	const worker = async () => {
		while (next < items.length && !signal?.aborted) {
			const item = items[next++];
			await work(item);
		}
	};
	await Promise.all(Array.from({ length: Math.min(limit, items.length) }, worker));
}

// The sizes a download test offers, in bytes; an upload moves a fifth of its download.
export const BANDWIDTH_SIZES = [10 << 20, 50 << 20, 100 << 20] as const;
export const DEFAULT_BANDWIDTH_SIZE = BANDWIDTH_SIZES[1];
export const uploadSize = (download: number): number => Math.max(Math.round(download / 5), 1 << 20);

export type BandwidthLevel = LatencyLevel;

// Over 50 Mbps streams 4K, under 10 Mbps stalls HD video.
export function bandwidthLevel(result: Bandwidth | null | undefined): BandwidthLevel {
	if (!result || result.error || !result.mbps) return 'failed';
	if (result.mbps >= 50) return 'good';
	if (result.mbps >= 10) return 'fair';
	return 'poor';
}

export const formatMbps = (mbps: number): string =>
	mbps >= 100 ? Math.round(mbps).toString() : mbps >= 10 ? mbps.toFixed(1) : mbps.toFixed(2);

export const formatMB = (bytes: number): string => {
	const mb = bytes / (1 << 20);
	return mb >= 10 ? Math.round(mb).toString() : mb.toFixed(1);
};

// The colour of a measured value by its level.
export const LEVEL_TEXT: Record<LatencyLevel, string> = {
	good: 'text-running',
	fair: 'text-warning',
	poor: 'text-danger',
	failed: 'text-danger'
};

// The results that stand for a probe the API refused, so that its row tells why.
export const failedLatency = (via: ProbeVia, url: string, error: string): Latency => ({
	via,
	url,
	total: 0,
	error
});

export const failedBandwidth = (
	via: ProbeVia,
	direction: Bandwidth['direction'],
	error: string
): Bandwidth => ({ via, direction, bytes: 0, seconds: 0, mbps: 0, error });

// The chosen keys with one switched, kept in the order of all.
export const toggled = (all: readonly string[], on: readonly string[], key: string): string[] =>
	all.filter((item) => (item === key ? !on.includes(key) : on.includes(item)));
