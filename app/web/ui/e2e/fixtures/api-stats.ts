import type { RuleStats, Snapshot, Stats, Summary } from '../../src/lib/types.ts';

// What GET /apis/stats answers, and the totals the pages derive from it.

// What GET /apis/stats/summary answers when GET /apis/stats answers snapshot.
export const summaryOf = (snapshot: Snapshot): Summary => ({
	since: snapshot.since,
	rules: (snapshot.rules ?? []).map(({ name, stats }) => ({ name, stats }))
});

const zero: Stats = {
	up: 0,
	down: 0,
	rate_up: 0,
	rate_down: 0,
	peak_rate_up: 0,
	peak_rate_down: 0,
	active: 0,
	total: 0,
	dials: 0,
	dial_failures: 0,
	latency_ms: 0,
	avg_latency_ms: 0
};

export const statsOf = (partial: Partial<Stats>): Stats => ({ ...zero, ...partial });

// office forwards through hop 2 (bastion, two URLs, dialed from this machine) into hop 1 (exit).
const OFFICE_EXIT_URL = 'socks5://demo:placeholder@hop-a.example:1080';
const BASTION_URL = 'ssh://ops@bastion.example:22';
const BASTION_2_URL = 'ssh://ops@bastion-2.example:22';
const EDGE_URL = 'ssh://ops@edge.example:22';

export const snapshotFixture: Snapshot = {
	since: '2026-09-19T08:00:00Z',
	rules: [
		{
			name: 'office',
			stats: statsOf({
				up: 5_242_880,
				down: 104_857_600,
				rate_up: 12_288,
				rate_down: 1_048_576,
				peak_rate_up: 65_536,
				peak_rate_down: 4_194_304,
				active: 3,
				total: 120,
				dials: 118,
				dial_failures: 2,
				latency_ms: 41.2,
				avg_latency_ms: 38.7,
				last_active: '2026-09-19T08:59:58Z'
			}),
			listen: [],
			forward: [
				{
					index: 0,
					parent_index: 1,
					stats: statsOf({
						up: 5_242_880,
						down: 104_857_600,
						rate_up: 12_288,
						rate_down: 1_048_576,
						peak_rate_up: 65_536,
						peak_rate_down: 4_194_304,
						active: 3,
						total: 120,
						dials: 118,
						dial_failures: 2,
						latency_ms: 41.2,
						avg_latency_ms: 38.7,
						last_active: '2026-09-19T08:59:58Z',
						last_up: '2026-09-19T08:59:57Z',
						last_down: '2026-09-19T08:59:58Z'
					}),
					urls: [
						{
							url: OFFICE_EXIT_URL,
							stats: statsOf({
								up: 5_242_880,
								down: 104_857_600,
								rate_up: 12_288,
								rate_down: 1_048_576,
								peak_rate_up: 65_536,
								peak_rate_down: 4_194_304,
								active: 3,
								total: 120,
								dials: 118,
								dial_failures: 2,
								latency_ms: 41.2,
								avg_latency_ms: 38.7,
								last_active: '2026-09-19T08:59:58Z',
								last_up: '2026-09-19T08:59:57Z',
								last_down: '2026-09-19T08:59:58Z'
							})
						}
					]
				},
				{
					index: 1,
					parent_index: -1,
					// The hop peak is the true server-side peak: below the sum of its URL peaks.
					stats: statsOf({
						up: 5_300_000,
						down: 105_000_000,
						rate_up: 12_500,
						rate_down: 1_050_000,
						peak_rate_up: 70_000,
						peak_rate_down: 4_300_000,
						active: 2,
						total: 9,
						dials: 9,
						dial_failures: 1,
						latency_ms: 18.4,
						avg_latency_ms: 20.1,
						last_active: '2026-09-19T08:59:58Z',
						last_up: '2026-09-19T08:59:57Z',
						last_down: '2026-09-19T08:59:58Z'
					}),
					urls: [
						{
							url: BASTION_URL,
							stats: statsOf({
								up: 4_000_000,
								down: 80_000_000,
								rate_up: 10_000,
								rate_down: 800_000,
								peak_rate_up: 60_000,
								peak_rate_down: 4_000_000,
								active: 1,
								total: 6,
								dials: 6,
								dial_failures: 0,
								latency_ms: 18.4,
								avg_latency_ms: 19.0,
								last_active: '2026-09-19T08:59:58Z',
								last_up: '2026-09-19T08:59:57Z',
								last_down: '2026-09-19T08:59:58Z'
							})
						},
						{
							url: BASTION_2_URL,
							stats: statsOf({
								up: 1_300_000,
								down: 25_000_000,
								rate_up: 2_500,
								rate_down: 250_000,
								peak_rate_up: 30_000,
								peak_rate_down: 2_000_000,
								active: 1,
								total: 3,
								dials: 3,
								dial_failures: 1,
								latency_ms: 25.0,
								avg_latency_ms: 22.3,
								last_active: '2026-09-19T08:45:00Z',
								last_up: '2026-09-19T08:44:59Z',
								last_down: '2026-09-19T08:45:00Z'
							})
						}
					]
				}
			],
			// Listed in first-seen order; the UI orders them by last_active, the never-active one last.
			targets: [
				{
					network: 'tcp',
					address: 'example.com:443',
					via: BASTION_URL,
					stats: statsOf({
						up: 3_000_000,
						down: 60_000_000,
						active: 1,
						total: 80,
						dials: 80,
						dial_failures: 2,
						latency_ms: 40.1,
						avg_latency_ms: 39.0,
						last_active: '2026-09-19T08:59:50Z'
					})
				},
				{
					network: 'udp',
					address: 'cdn.example.net:443',
					via: BASTION_2_URL,
					stats: statsOf({
						up: 2_000_000,
						down: 40_000_000,
						active: 1,
						total: 30,
						dials: 30,
						latency_ms: 22.0,
						avg_latency_ms: 24.5,
						last_active: '2026-09-19T08:59:58Z'
					})
				},
				{
					network: 'tcp',
					address: '10.1.2.3:8080',
					via: '',
					stats: statsOf({
						up: 242_880,
						down: 4_857_600,
						active: 1,
						total: 10,
						dials: 10,
						latency_ms: 1.2,
						avg_latency_ms: 1.5
					})
				}
			],
			connections: [
				{
					id: 101,
					network: 'tcp',
					client: '127.0.0.1:18094',
					process: { pid: 4242, name: 'curl' },
					target: 'example.com:443',
					via: BASTION_URL,
					path: [
						{ index: 0, url: OFFICE_EXIT_URL, dialed: true },
						{ index: 1, url: BASTION_URL, dialed: true }
					],
					started: '2026-09-19T08:58:30Z',
					stats: statsOf({
						up: 12_288,
						down: 1_048_576,
						rate_up: 1_024,
						rate_down: 524_288,
						peak_rate_up: 4_096,
						peak_rate_down: 1_048_576,
						active: 1,
						total: 1,
						last_up: '2026-09-19T08:59:57Z',
						last_down: '2026-09-19T08:59:58Z'
					})
				},
				{
					id: 102,
					network: 'udp',
					client: '127.0.0.1:18095',
					process: { pid: 777, name: 'Google Chrome Helper' },
					// QUIC: one UDP session through the SOCKS5 way.
					target: 'cdn.example.net:443',
					via: BASTION_2_URL,
					// A cached transport: nothing was dialed for this connection.
					path: [
						{ index: 0, url: '', dialed: false },
						{ index: 1, url: BASTION_2_URL, dialed: false }
					],
					started: '2026-09-19T08:59:10Z',
					stats: statsOf({
						up: 2_048,
						down: 65_536,
						rate_up: 512,
						rate_down: 16_384,
						peak_rate_up: 2_048,
						peak_rate_down: 65_536,
						active: 1,
						total: 1,
						last_up: '2026-09-19T08:59:50Z',
						last_down: '2026-09-19T08:59:55Z'
					})
				},
				{
					id: 103,
					network: 'tcp',
					client: '[::1]:52000',
					target: '10.1.2.3:8080',
					via: '',
					path: null,
					started: '2026-09-19T08:59:50Z',
					stats: statsOf({ active: 1, total: 1 })
				}
			],
			// Three older targets fell off the per-rule list; their bytes stay in the rule totals.
			targets_evicted: 3
		},
		{
			name: 'mirror',
			stats: statsOf({
				up: 1_048_576,
				down: 2_097_152,
				rate_up: 2_048,
				rate_down: 4_096,
				peak_rate_up: 8_192,
				peak_rate_down: 16_384,
				active: 1,
				total: 4,
				dials: 4,
				latency_ms: 12.5,
				avg_latency_ms: 11.9
			}),
			listen: [],
			forward: [
				{
					index: 0,
					parent_index: -1,
					stats: statsOf({
						up: 1_048_576,
						down: 2_097_152,
						rate_up: 2_048,
						rate_down: 4_096,
						peak_rate_up: 8_192,
						peak_rate_down: 16_384,
						active: 1,
						total: 4,
						dials: 4,
						latency_ms: 12.5,
						avg_latency_ms: 11.9,
						last_active: '2026-09-19T08:30:00Z',
						last_up: '2026-09-19T08:59:00Z',
						last_down: '2026-09-19T08:59:30Z'
					}),
					urls: [
						{
							url: BASTION_URL,
							stats: statsOf({
								up: 1_048_576,
								down: 2_097_152,
								rate_up: 2_048,
								rate_down: 4_096,
								peak_rate_up: 8_192,
								peak_rate_down: 16_384,
								active: 1,
								total: 4,
								dials: 4,
								latency_ms: 12.5,
								avg_latency_ms: 11.9,
								last_active: '2026-09-19T08:30:00Z',
								last_up: '2026-09-19T08:59:00Z',
								last_down: '2026-09-19T08:59:30Z'
							})
						}
					]
				}
			],
			targets: [
				{
					network: 'tcp',
					address: '10.0.0.5:5432',
					via: BASTION_URL,
					stats: statsOf({ up: 1_048_576, down: 2_097_152, active: 1, total: 4 })
				}
			],
			connections: [
				{
					id: 201,
					network: 'tcp',
					client: '127.0.0.1:60000',
					process: { pid: 9, name: 'psql' },
					target: '10.0.0.5:5432',
					via: BASTION_URL,
					path: [{ index: 0, url: BASTION_URL, dialed: true }],
					started: '2026-09-19T08:30:00Z',
					stats: statsOf({
						up: 1_048_576,
						down: 2_097_152,
						rate_up: 2_048,
						rate_down: 4_096,
						peak_rate_up: 8_192,
						peak_rate_down: 16_384,
						active: 1,
						total: 1,
						last_up: '2026-09-19T08:59:00Z',
						last_down: '2026-09-19T08:59:30Z'
					})
				}
			],
			targets_evicted: 0
		},
		{
			name: 'db-tunnel',
			stats: statsOf({ dials: 3, dial_failures: 3 }),
			listen: [
				{
					index: 0,
					parent_index: -1,
					stats: statsOf({ dials: 3, dial_failures: 3 }),
					urls: [{ url: EDGE_URL, stats: statsOf({ dials: 3, dial_failures: 3 }) }]
				}
			],
			forward: null,
			targets: null,
			connections: null,
			targets_evicted: 0
		}
	]
};

// What the server counts for the rule home of routedRulesFixture, whose way forks: the hop of its
// own way first, then those of the ways of its routes, each reached through the hop before it.
export const routedStatsFixture: RuleStats = {
	name: 'home',
	stats: statsOf({ up: 4_096, down: 8_192, active: 2, total: 9, dials: 9 }),
	listen: [],
	forward: [
		{
			index: 0,
			parent_index: -1,
			stats: statsOf({ up: 4_096, down: 8_192, active: 2, total: 6, dials: 6 }),
			urls: [
				{
					url: OFFICE_EXIT_URL,
					stats: statsOf({ up: 4_096, down: 8_192, active: 2, total: 6, dials: 6 })
				}
			]
		},
		{
			index: 1,
			parent_index: 0,
			stats: statsOf({ up: 2_048, down: 4_096, active: 1, total: 3, dials: 3 }),
			urls: [
				{
					url: 'http://tokyo.example:8080',
					stats: statsOf({ up: 2_048, down: 4_096, active: 1, total: 3, dials: 3 })
				}
			]
		},
		{
			index: 2,
			parent_index: 1,
			stats: statsOf({ up: 1_024, down: 2_048, total: 1, dials: 1 }),
			urls: [
				{
					url: 'ssh://ops@osaka.example:22',
					stats: statsOf({ up: 1_024, down: 2_048, total: 1, dials: 1 })
				}
			]
		}
	],
	targets: null,
	// One open connection through route 3.1, one that matched none of the routes.
	connections: [
		{
			id: 301,
			network: 'tcp',
			client: '127.0.0.1:52000',
			target: 'git.example:22',
			via: 'ssh://ops@osaka.example:22',
			path: [
				{ index: 2, url: 'ssh://ops@osaka.example:22', dialed: true },
				{ index: 1, url: 'http://tokyo.example:8080', dialed: true },
				{ index: 0, url: OFFICE_EXIT_URL, dialed: true }
			],
			route: '2.0',
			started: '2026-09-19T08:58:30Z',
			stats: statsOf({ up: 512, down: 1_024, active: 1, total: 1 })
		},
		{
			id: 302,
			network: 'tcp',
			client: '127.0.0.1:52001',
			target: 'example.com:443',
			via: OFFICE_EXIT_URL,
			path: [{ index: 0, url: OFFICE_EXIT_URL, dialed: true }],
			route: '*',
			started: '2026-09-19T08:59:00Z',
			stats: statsOf({ up: 256, down: 2_048, active: 1, total: 1 })
		}
	],
	targets_evicted: 0,
	// By the routes they took: 1 refused them, 2 connected directly, 3 went on through tokyo, then
	// 3.1 through osaka or none of its fork; what matched none of them left after hop-a.
	routes: [
		{ path: '*', stats: statsOf({ up: 2_048, down: 4_096, active: 1, total: 3, dials: 3 }) },
		{ path: '0', stats: statsOf({ dials: 4, dial_failures: 4 }) },
		{ path: '1', stats: statsOf({ up: 8_192, down: 65_536, total: 2, dials: 2 }) },
		{ path: '2', stats: statsOf({ up: 2_048, down: 4_096, active: 1, total: 3, dials: 3 }) },
		{ path: '2.*', stats: statsOf({ up: 1_024, down: 2_048, total: 2, dials: 2 }) },
		{ path: '2.0', stats: statsOf({ up: 1_024, down: 2_048, active: 1, total: 1, dials: 1 }) }
	]
};

// The hosts page aggregates the hop URLs above; spelled out so tests assert numbers.
export const hostsTotals = {
	// bastion.example: office hop 2 URL + mirror hop 1 URL.
	bastionUp: '4.8 MB',
	bastionDown: '78.3 MB',
	bastionPeakDown: '3.8 MB/s',
	bastionConnections: '2 / 10',
	// (6 × 19.0 + 4 × 11.9) / 10
	bastionAvgLatency: '16.2 ms',
	order: ['hop-a.example', 'bastion.example', 'bastion-2.example', 'edge.example']
};

// Totals over snapshotFixture, spelled out so tests assert numbers rather than recompute them.
export const snapshotTotals = {
	active: 4,
	rateUp: '14.0 KB/s',
	rateDown: '1.0 MB/s',
	up: '6.0 MB',
	down: '102.0 MB'
};
