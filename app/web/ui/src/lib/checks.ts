import { diagnosticsApi, errorMessage, isAborted } from './api';
import type { DNSLeak, ExitIP, Exits, IPv6Exit, ProbeVia, UDPTest } from './types';

// The checks of one way. Every request is JumpWay's, made by the backend through the way: none is this browser's, so
// that what is found is the way's and nothing else's. A probe is one request of the backend.

// What each probe asks: the address the sites see, the DNS servers that resolve names, the address services in each
// region, UDP through STUN, and IPv6.
export interface ProbeResults {
	ip: ExitIP;
	dns: DNSLeak;
	exits: Exits;
	udp: UDPTest;
	ipv6: IPv6Exit;
}

export type ProbeName = keyof ProbeResults;

// What came back of each probe of a check: absent when not asked, null while it runs.
export type WayResults = { [K in ProbeName]?: ProbeResults[K] | null };

// What a probe is asked for besides the way: the regions whose address services to ask.
export interface ProbeOptions {
	regions?: readonly string[];
}

interface Probe<K extends ProbeName> {
	ask: (via: ProbeVia, signal: AbortSignal, options: ProbeOptions) => Promise<ProbeResults[K]>;
	// The result that stands for a failure of the request itself.
	failed: (via: ProbeVia, error: string) => ProbeResults[K];
}

const PROBES: { [K in ProbeName]: Probe<K> } = {
	ip: {
		ask: (via, signal) => diagnosticsApi.exitIP(via, signal),
		failed: (via, error) => ({ via, error })
	},
	dns: {
		ask: (via, signal) => diagnosticsApi.dns(via, signal),
		failed: (via, error) => ({ via, servers: [], error })
	},
	exits: {
		ask: (via, signal, options) => diagnosticsApi.exits(via, signal, options.regions),
		failed: (via, error) => ({ via, sources: [], error })
	},
	udp: {
		ask: (via, signal) => diagnosticsApi.udp(via, signal),
		failed: (via, error) => ({ via, mappings: [], error })
	},
	ipv6: {
		ask: (via, signal) => diagnosticsApi.ipv6(via, signal),
		failed: (via, error) => ({ via, error })
	}
};

// A probe through the way; its failure is the result that tells it, null when it was stopped meanwhile.
async function runProbe<K extends ProbeName>(
	name: K,
	via: ProbeVia,
	signal: AbortSignal,
	options: ProbeOptions = {}
): Promise<ProbeResults[K] | null> {
	const probe = PROBES[name] as Probe<K>;
	try {
		const result = await probe.ask(via, signal, options);
		return signal.aborted ? null : result;
	} catch (error) {
		return isAborted(error) ? null : probe.failed(via, errorMessage(error));
	}
}

// The probes through one way, at once, each result handed to set as it comes back.
export async function runProbes(
	names: readonly ProbeName[],
	via: ProbeVia,
	signal: AbortSignal,
	options: ProbeOptions,
	set: <K extends ProbeName>(name: K, result: ProbeResults[K]) => void
): Promise<void> {
	await Promise.all(
		names.map(async (name) => {
			const result = await runProbe(name, via, signal, options);
			if (result) set(name, result);
		})
	);
}
