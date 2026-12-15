import type {
	Address,
	Defaults,
	DNS,
	GeoSources,
	IP,
	IPLocation,
	NoProxy,
	PrivilegedStatus,
	ProcessCounts,
	ProcessReport,
	RawConfig,
	Rule,
	RuleStatus,
	Snapshot,
	Stats,
	Status,
	TPROXY,
	TPROXYExplanation,
	TUN,
	TUNExplanation,
	UDP
} from '../../src/lib/types.ts';

// Shared by the Vitest shell tests and the Playwright mock API. Credentials are placeholders.

// Backend errors echo proxy URLs verbatim; the UI must show these masked and never the secret.
export const LEAKY_URL = 'socks5://review-user:review-secret@host:bad';
export const LEAKY_SSH_URL = 'ssh://ops:review-secret@edge.example:22';
export const SECRET = 'review-secret';

export const statusFixture: Status = {
	address: '127.0.0.1:1088',
	running: true,
	error: `rules[3].forward.way[0]: invalid proxy URL "${LEAKY_URL}": parse "${LEAKY_URL}": invalid port ":bad" after host (e.g. socks5://host:1080)`,
	rules: [
		{ name: 'office', address: '127.0.0.1:18097', remote: false, running: true },
		{
			name: 'mirror',
			address: '127.0.0.1:18098',
			target: '10.0.0.5:5432',
			remote: false,
			running: true
		},
		{
			name: 'db-tunnel',
			address: '0.0.0.0:18099',
			target: '127.0.0.1:5432',
			remote: true,
			running: false,
			attempt: 3,
			error: `listen through "${LEAKY_SSH_URL}": ssh: handshake failed: dial tcp 203.0.113.9:22: connection refused`
		},
		{ name: 'lab', address: '127.0.0.1:18100', remote: false, running: false }
	]
};

export const rulesFixture: Rule[] = [
	{
		name: 'office',
		listen: { host: '127.0.0.1', port: 18097 },
		forward: {
			way: [
				'socks5://demo:placeholder@hop-a.example:1080',
				{ lb: ['ssh://ops@bastion.example:22', 'ssh://ops@bastion-2.example:22'] }
			]
		}
	},
	{
		name: 'mirror',
		listen: { host: '127.0.0.1', port: 18098 },
		forward: { host: '10.0.0.5', port: 5432, way: ['ssh://ops@bastion.example:22'] }
	},
	{
		name: 'db-tunnel',
		listen: { host: '0.0.0.0', port: 18099, way: ['ssh://ops@edge.example:22'] },
		forward: { host: '127.0.0.1', port: 5432 }
	},
	{
		name: 'lab',
		disabled: true,
		listen: { host: '127.0.0.1', port: 18100, username: 'demo', password: 'placeholder' },
		forward: {}
	}
];

// Virtual endpoints, kept apart so the four-rule counts above stay valid: many entries share
// one exit channel; orphan forwards to a channel nobody listens on (allowed, dangling).
export const virtualRulesFixture: Rule[] = [
	{ name: 'shared-exit', listen: { host: '', port: 0, virtual: 'exit' }, forward: {} },
	{ name: 'lan-entry', listen: { host: '0.0.0.0', port: 18101 }, forward: { virtual: 'exit' } },
	{ name: 'orphan', listen: { host: '127.0.0.1', port: 18102 }, forward: { virtual: 'missing' } }
];

export const protocolRulesFixture: Rule[] = [
	{
		name: 'ss-only',
		listen: {
			host: '0.0.0.0',
			port: 18200,
			protocols: [{ type: 'ss', password: 'placeholder', cipher: 'chacha20-ietf-poly1305' }]
		},
		forward: {}
	},
	{
		name: 'mixed',
		listen: {
			host: '127.0.0.1',
			port: 18201,
			username: 'demo',
			password: 'placeholder',
			protocols: [
				{ type: 'http' },
				{ type: 'socks5', username: 'socks-user', password: 'socks-pass' }
			]
		},
		forward: {}
	}
];

// office's status entry while the TUN runs through it: the runtime names the interface.
export const tunStatusFixture: RuleStatus = {
	name: 'office',
	address: '127.0.0.1:18097',
	remote: false,
	running: true,
	tun: 'utun5'
};

// office's status entry while the TPROXY entry runs through it: the runtime names the packet filter backend.
export const tproxyStatusFixture: RuleStatus = {
	name: 'office',
	address: '127.0.0.1:18097',
	remote: false,
	running: true,
	tproxy: 'iptables'
};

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

export const webUIFixture: Address = { host: '127.0.0.1', port: 1088 };

// from_file is null as the Go server encodes an absent list.
export const noProxyFixture: NoProxy = {
	list: ['localhost', '127.0.0.1', '10.0.0.0/8'],
	from_env: ['NO_PROXY', 'no_proxy'],
	from_file: null
};

// No udp key: every UDP setting is the default, as the Go server encodes it.
export const udpFixture: UDP = {};

// No dns key: every DNS setting is the default, as the Go server encodes it.
export const dnsFixture: DNS = {};

// No ip key: both IP families are kept.
export const ipFixture: IP = {};

// No tun nor tproxy key: every TUN and TPROXY setting is the default.
export const tunFixture: TUN = {};
export const tproxyFixture: TPROXY = {};

// The defaults of JumpWay on Linux, as GET /defaults reports them.
export const defaultsFixture: Defaults = {
	udp: { idle: 60 },
	dns: { idle: 10 },
	ip: {},
	tun: {
		name: 'jumpway',
		addresses: ['198.18.0.1/30', 'fd00:6a77:7761::1/64'],
		mtu: 1500,
		rules: ['pass->100.64.0.0/10,fd7a:115c:a1e0::/48,@no_proxy', 'tcp', 'udp'],
		stack: 'gvisor'
	},
	tproxy: {
		backend: 'iptables',
		rules: [
			'udp->53',
			'tcp->53',
			'pass->@reserved,@local,@no_proxy',
			'pass:udp->67..68,137..138,1900,5353,41641',
			'tcp',
			'udp'
		]
	}
};

// Every field empty: the defaults.
export const ipLocationFixture: IPLocation = {};

// The privileged service, installed and running, as JumpWay keeps it by default.
export const privilegedFixture: PrivilegedStatus = {
	supported: true,
	elevated: false,
	keep: true,
	installed: true,
	listening: true
};

export const geoSourcesFixture: GeoSources = {
	country: [
		'iptoasn-ip2asn-country',
		'sapics-dbip-city',
		'sapics-geolite2-country',
		'sapics-server-country',
		'tdulcet-geolite2-zh-cn-city'
	],
	asn: ['iptoasn-ip2asn-asn', 'sapics-geolite2-asn', 'sapics-origin-asn'],
	default_country: 'sapics-geolite2-country',
	default_asn: 'sapics-origin-asn',
	min_update_interval: '1h0m0s',
	cache_dir: '/home/alice/.jumpway/cache/iplocation'
};

// Comments, blank lines and odd spacing must survive the round trip untouched.
export const rawFixture: RawConfig = {
	yaml: [
		'# JumpWay configuration',
		'web_ui:',
		'  host: 127.0.0.1',
		'  port: 1088',
		'',
		'rules:',
		'  - name: office    # main proxy',
		'    listen:',
		'      host: 127.0.0.1',
		'      port:   18097',
		'    forward:',
		'      way:',
		'        - socks5://demo:placeholder@hop-a.example:1080',
		'',
		'no_proxy:',
		'  list: [localhost, 127.0.0.1]',
		''
	].join('\n')
};

const counts = (partial: Partial<ProcessCounts>): ProcessCounts => ({
	proxied: 0,
	jumpway: 0,
	direct: 0,
	local: 0,
	listen: 0,
	self: 0,
	...partial
});

// As /apis/processes orders them: JumpWay first, then by name.
export const processesFixture: ProcessReport = {
	unattributed: 3,
	processes: [
		{
			pid: 4000,
			name: 'jumpway',
			exe: '/usr/local/bin/jumpway',
			user: 'alice',
			self: true,
			counts: counts({ listen: 2, self: 2 }),
			sockets: [
				{ proto: 'tcp', family: 4, state: 'LISTEN', local: '127.0.0.1:1088', route: 'listen' },
				{ proto: 'tcp', family: 4, state: 'LISTEN', local: '127.0.0.1:18097', route: 'listen' },
				{
					proto: 'tcp',
					family: 4,
					state: 'ESTABLISHED',
					local: '10.0.0.2:40000',
					remote: '203.0.113.9:22',
					route: 'self'
				},
				{
					proto: 'tcp',
					family: 4,
					state: 'ESTABLISHED',
					local: '127.0.0.1:18097',
					remote: '127.0.0.1:50001',
					route: 'self'
				}
			]
		},
		{
			pid: 4242,
			name: 'curl',
			exe: '/usr/bin/curl',
			user: 'alice',
			counts: counts({ proxied: 1 }),
			sockets: [
				{
					proto: 'tcp',
					family: 4,
					state: 'ESTABLISHED',
					local: '127.0.0.1:50001',
					remote: '127.0.0.1:18097',
					route: 'proxied',
					connection: { id: 1, rule: 'office', target: 'example.com:443' }
				}
			]
		},
		{
			pid: 5100,
			name: 'electron-app',
			// A macOS helper: far longer than the header has room for.
			exe: '/Applications/Electron App.app/Contents/Frameworks/Electron App Helper (Renderer).app/Contents/MacOS/Electron App Helper (Renderer)',
			user: 'alice',
			counts: counts({ direct: 2, listen: 1 }),
			sockets: [
				{
					proto: 'tcp',
					family: 6,
					state: 'ESTABLISHED',
					local: '[2001:db8::2]:50100',
					remote: '[2001:db8::99]:443',
					route: 'direct'
				},
				{
					proto: 'udp',
					family: 4,
					local: '10.0.0.2:50101',
					remote: '198.51.100.53:53',
					route: 'direct'
				},
				{ proto: 'udp', family: 4, local: '0.0.0.0:5353', route: 'listen' }
			]
		},
		{
			pid: 300,
			name: 'nginx',
			counts: counts({ listen: 1, local: 1 }),
			sockets: [
				{
					proto: 'tcp',
					family: 6,
					state: 'ESTABLISHED',
					local: '[::1]:50007',
					remote: '[::1]:6379',
					route: 'local'
				},
				{ proto: 'tcp', family: 4, state: 'LISTEN', local: '0.0.0.0:80', route: 'listen' }
			]
		}
	]
};

// What POST /tun/explain answers, as the tray computes it on Linux, for the rules udp->53, tcp->53,
// office=tcp->@office, pass->@reserved,@no_proxy, reject:quic, pass:tls->*.example.com, tcp and udp, the set
// office of 10.8.0.0/16 and 192.0.2.10 and the no_proxy network 203.0.113.0/24.
export const tunExplanationFixture: TUNExplanation = {
	routes: [
		'0.0.0.0/2',
		'64.0.0.0/3',
		'96.0.0.0/4',
		'112.0.0.0/5',
		'120.0.0.0/6',
		'124.0.0.0/7',
		'126.0.0.0/8',
		'128.0.0.0/3',
		'160.0.0.0/5',
		'168.0.0.0/8',
		'169.0.0.0/9',
		'169.128.0.0/10',
		'169.192.0.0/11',
		'169.224.0.0/12',
		'169.240.0.0/13',
		'169.248.0.0/14',
		'169.252.0.0/15',
		'169.255.0.0/16',
		'170.0.0.0/7',
		'172.0.0.0/6',
		'176.0.0.0/4',
		'192.0.0.0/3',
		'64:ff9b::/96',
		'64:ff9b:1::/48',
		'100::/8',
		'200::/7',
		'400::/6',
		'800::/5',
		'1000::/4',
		'2000::/3',
		'4000::/2',
		'8000::/2',
		'c000::/3',
		'e000::/4',
		'f000::/5',
		'f800::/6',
		'fc00::/7',
		'fe00::/9',
		'fec0::/10'
	],
	process: {
		rules: [
			{
				rule: 'udp->53',
				action: 'capture',
				network: 'udp',
				ports: ['53']
			},
			{
				rule: 'tcp->53',
				action: 'capture',
				network: 'tcp',
				ports: ['53']
			},
			{
				rule: 'office=tcp->@office',
				action: 'capture',
				name: 'office',
				network: 'tcp',
				destinations: ['@office']
			},
			{
				rule: 'pass->@reserved,@no_proxy',
				action: 'pass',
				destinations: ['@reserved', '@no_proxy']
			},
			{
				rule: 'reject:quic',
				action: 'reject',
				network: 'udp',
				protocol: 'quic',
				sniffs: true
			},
			{
				rule: 'pass:tls->*.example.com',
				action: 'pass',
				network: 'tcp',
				protocol: 'tls',
				destinations: ['*.example.com'],
				sniffs: true
			},
			{
				rule: 'tcp',
				action: 'capture',
				network: 'tcp'
			},
			{
				rule: 'udp',
				action: 'capture',
				network: 'udp'
			}
		],
		sets: [
			{
				name: 'office',
				networks: ['10.8.0.0/16', '192.0.2.10/32']
			},
			{
				name: 'reserved',
				networks: [
					'0.0.0.0/8',
					'10.0.0.0/8',
					'100.64.0.0/10',
					'127.0.0.0/8',
					'169.254.0.0/16',
					'172.16.0.0/12',
					'192.0.2.0/24',
					'192.88.99.0/24',
					'192.168.0.0/16',
					'198.18.0.0/15',
					'198.51.100.0/24',
					'203.0.113.0/24',
					'224.0.0.0/4',
					'240.0.0.0/4',
					'255.255.255.255/32',
					'::/128',
					'::1/128',
					'100::/64',
					'2001:db8::/32',
					'fc00::/7',
					'fe80::/10',
					'ff00::/8'
				]
			},
			{
				name: 'no_proxy',
				networks: ['203.0.113.0/24']
			}
		]
	}
};

// What POST /tproxy/explain answers with the iptables backend for the rules udp->53, tcp->53,
// pass->@reserved,@local,@no_proxy, reject:quic, pass:tls->*.example.com, tcp and udp, with the
// no_proxy 203.0.113.0/24.
export const tproxyExplanationFixture: TPROXYExplanation = {
	backend: 'iptables',
	sockets: [
		{ network: 'tcp', port: 65001, families: ['IPv4', 'IPv6'] },
		{ network: 'udp', port: 65002, families: ['IPv4', 'IPv6'] },
		{ network: 'udp', target: 53, port: 65003, families: ['IPv4', 'IPv6'] }
	],
	rules: [
		{
			rule: { rule: 'udp->53', action: 'capture', network: 'udp', ports: ['53'] },
			networks: ['udp'],
			action: 'capture',
			port: 65003,
			families: ['IPv4', 'IPv6']
		},
		{
			rule: { rule: 'tcp->53', action: 'capture', network: 'tcp', ports: ['53'] },
			networks: ['tcp'],
			action: 'capture',
			port: 65001,
			families: ['IPv4', 'IPv6']
		},
		{
			rule: {
				rule: 'pass->@reserved,@no_proxy,@local',
				action: 'pass',
				destinations: ['@reserved', '@no_proxy', '@local']
			},
			networks: ['tcp', 'udp'],
			action: 'pass',
			families: ['IPv4', 'IPv6'],
			narrow: [
				'192.0.2.0/24',
				'192.88.99.0/24',
				'198.51.100.0/24',
				'203.0.113.0/24',
				'::/127',
				'100::/64'
			]
		},
		{
			rule: {
				rule: 'reject:quic',
				action: 'reject',
				network: 'udp',
				protocol: 'quic',
				sniffs: true
			},
			networks: ['udp'],
			action: 'capture',
			port: 65002,
			families: ['IPv4', 'IPv6']
		},
		{
			rule: { rule: 'tcp', action: 'capture', network: 'tcp' },
			networks: ['tcp'],
			action: 'capture',
			port: 65001,
			families: ['IPv4', 'IPv6']
		},
		{
			rule: { rule: 'udp', action: 'capture', network: 'udp' },
			networks: ['udp'],
			action: 'capture',
			port: 65002,
			families: ['IPv4', 'IPv6']
		}
	],
	sets: [
		{
			name: 'reserved',
			ipv4: [
				'0.0.0.0/8',
				'10.0.0.0/8',
				'100.64.0.0/10',
				'127.0.0.0/8',
				'169.254.0.0/16',
				'172.16.0.0/12',
				'192.0.2.0/24',
				'192.88.99.0/24',
				'192.168.0.0/16',
				'198.18.0.0/15',
				'198.51.100.0/24',
				'203.0.113.0/24',
				'224.0.0.0/4',
				'240.0.0.0/4',
				'255.255.255.255/32'
			],
			ipv6: ['::/128', '::1/128', '100::/64', '2001:db8::/32', 'fc00::/7', 'fe80::/10', 'ff00::/8']
		},
		{ name: 'no_proxy', ipv4: ['203.0.113.0/24'], ipv6: [] }
	],
	process: [
		{
			families: ['IPv4', 'IPv6'],
			rules: {
				rules: [
					{ rule: 'udp->53', action: 'capture', network: 'udp', ports: ['53'] },
					{ rule: 'tcp->53', action: 'capture', network: 'tcp', ports: ['53'] },
					{
						rule: 'pass->@reserved,@no_proxy,@local',
						action: 'pass',
						destinations: ['@reserved', '@no_proxy', '@local']
					},
					{ rule: 'reject:quic', action: 'reject', network: 'udp', protocol: 'quic', sniffs: true },
					{
						rule: 'pass:tls->*.example.com',
						action: 'pass',
						network: 'tcp',
						protocol: 'tls',
						destinations: ['*.example.com'],
						sniffs: true
					},
					{ rule: 'tcp', action: 'capture', network: 'tcp' },
					{ rule: 'udp', action: 'capture', network: 'udp' }
				],
				sets: [
					{
						name: 'reserved',
						networks: [
							'0.0.0.0/8',
							'10.0.0.0/8',
							'100.64.0.0/10',
							'127.0.0.0/8',
							'169.254.0.0/16',
							'172.16.0.0/12',
							'192.0.2.0/24',
							'192.88.99.0/24',
							'192.168.0.0/16',
							'198.18.0.0/15',
							'198.51.100.0/24',
							'203.0.113.0/24',
							'224.0.0.0/4',
							'240.0.0.0/4',
							'255.255.255.255/32',
							'::/128',
							'::1/128',
							'100::/64',
							'2001:db8::/32',
							'fc00::/7',
							'fe80::/10',
							'ff00::/8'
						]
					},
					{ name: 'no_proxy', networks: ['203.0.113.0/24'] }
				]
			}
		}
	],
	families: [
		{
			family: 'IPv4',
			system: [
				{
					command: 'iptables-restore -w --noflush',
					text: '*nat\n:TPROXY_OUTPUT - [0:0]\n-A TPROXY_OUTPUT -m mark --mark 0x2e -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp --dport 53 -j REDIRECT --to-ports 65003 -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp --dport 53 --syn -j REDIRECT --to-ports 65001 -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d 0.0.0.0/8 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d 10.0.0.0/8 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d 100.64.0.0/10 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d 127.0.0.0/8 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d 169.254.0.0/16 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d 172.16.0.0/12 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d 192.168.0.0/16 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d 198.18.0.0/15 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d 224.0.0.0/3 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -m addrtype --dst-type LOCAL -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d 0.0.0.0/8 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d 10.0.0.0/8 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d 100.64.0.0/10 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d 127.0.0.0/8 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d 169.254.0.0/16 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d 172.16.0.0/12 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d 192.168.0.0/16 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d 198.18.0.0/15 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d 224.0.0.0/3 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -m addrtype --dst-type LOCAL -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -j REDIRECT --to-ports 65002 -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp --syn -j REDIRECT --to-ports 65001 -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -j REDIRECT --to-ports 65002 -m comment --comment tproxy\n-A OUTPUT -p tcp -j TPROXY_OUTPUT -m comment --comment tproxy\n-A OUTPUT -p udp -j TPROXY_OUTPUT -m comment --comment tproxy\nCOMMIT\n'
				}
			]
		},
		{
			family: 'IPv6',
			system: [
				{
					command: 'ip6tables-restore -w --noflush',
					text: '*nat\n:TPROXY_OUTPUT - [0:0]\n-A TPROXY_OUTPUT -m mark --mark 0x2e -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp --dport 53 -j REDIRECT --to-ports 65003 -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp --dport 53 --syn -j REDIRECT --to-ports 65001 -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d 2001:db8::/32 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d fc00::/7 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d fe80::/10 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -d ff00::/8 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp -m addrtype --dst-type LOCAL -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d 2001:db8::/32 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d fc00::/7 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d fe80::/10 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -d ff00::/8 -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -m addrtype --dst-type LOCAL -j RETURN -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -j REDIRECT --to-ports 65002 -m comment --comment tproxy\n-A TPROXY_OUTPUT -p tcp --syn -j REDIRECT --to-ports 65001 -m comment --comment tproxy\n-A TPROXY_OUTPUT -p udp -j REDIRECT --to-ports 65002 -m comment --comment tproxy\n-A OUTPUT -p tcp -j TPROXY_OUTPUT -m comment --comment tproxy\n-A OUTPUT -p udp -j TPROXY_OUTPUT -m comment --comment tproxy\nCOMMIT\n'
				}
			]
		}
	]
};
