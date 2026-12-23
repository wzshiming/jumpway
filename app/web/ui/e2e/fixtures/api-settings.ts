import type {
	Address,
	Defaults,
	DefaultSettings,
	DNS,
	FakeIP,
	GeoSources,
	IP,
	IPLocation,
	Lists,
	ListStatus,
	Nodes,
	NoProxy,
	CompatibilityOption,
	PrivilegedStatus,
	RawConfig,
	Routing,
	SystemHosts,
	TPROXY,
	Capture,
	CaptureAssign,
	CaptureEntry,
	CaptureMode,
	CaptureShare,
	TUN,
	UDP
} from '../../src/lib/types.ts';

// What the /apis/configs endpoints of the settings answer: each section, the defaults, the
// privileged service, the IP location sources and the raw YAML.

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

// The hosts file of the system as GET /system-hosts reads it on Linux.
export const systemHostsFixture: SystemHosts = {
	path: '/etc/hosts',
	entries: [
		{ domain: 'localhost', addresses: ['127.0.0.1', '::1'] },
		{ domain: 'ip6-localhost', addresses: ['::1'] },
		{ domain: 'nas.lan', addresses: ['192.168.1.2'] }
	],
	total: 3
};

// No ip key: both IP families are kept.
export const ipFixture: IP = {};

// No tun nor tproxy key: every TUN and TPROXY setting is the default.
export const tunFixture: TUN = {};
export const tproxyFixture: TPROXY = {};

// The transparent proxy carried by office, the TUN alone.
export const captureFixture: Capture = { mode: 'tun', rule: 'office' };

// The share of the traffic of the TUN alone.
export const captureAssignFixture: CaptureAssign = {
	tcp4: 'tun',
	tcp6: 'tun',
	udp4: 'tun',
	udp6: 'tun',
	dns: ''
};

// A share as the server tells it, simplified: each entry it runs has a rule per part, which captures
// the parts it takes and lets the others through.
export function shareFixture(
	assign: CaptureAssign | null,
	mode: CaptureMode = 'tun'
): CaptureShare {
	const parts = ['tcp4', 'tcp6', 'udp4', 'udp6', 'dns'] as const;
	const owner = (a: CaptureAssign, part: (typeof parts)[number]) =>
		part === 'dns' ? a.dns || a.udp4 : a[part];
	const a = assign ?? captureAssignFixture;
	const used = (entry: CaptureEntry) => parts.some((part) => owner(a, part) === entry);
	const presets = ['tun', 'tproxy', 'auto'];
	const backstop = !!a.backstop && !used('tproxy');
	const shared = used('tun') && (used('tproxy') || backstop);
	const rules = (entry: CaptureEntry) =>
		used(entry) || (entry === 'tproxy' && backstop)
			? parts.map((part) => {
					const action = owner(a, part) === entry ? 'capture' : 'pass';
					return {
						rule: (action === 'pass' ? 'pass:' : '') + part,
						decides: [{ part, action } as const]
					};
				})
			: [];
	return {
		assign,
		mode: assign ? (shared ? 'auto' : used('tproxy') ? 'tproxy' : 'tun') : mode,
		defaults: assign === null ? false : presets.length > 0 && (!shared || backstop) ? true : false,
		tun: rules('tun'),
		tproxy: rules('tproxy')
	};
}

// No fake_ip key: fake IP is off, its lists the defaults.
export const fakeIPFixture: FakeIP = {};

// The fake IP defaults, as GET /defaults reports them.
const fakeIPDefaults: FakeIP = {
	ranges: ['198.19.0.0/16', 'fd00:6a77:7761:1::/64'],
	filter: [
		'*.home.arpa',
		'*.internal',
		'*.lan',
		'*.local',
		'*.localdomain',
		'*.localhost',
		'*.msftconnecttest.com',
		'*.msftncsi.com',
		'*.ntp.org',
		'*.ts.net',
		'time.*.com'
	]
};

// The defaults of JumpWay on Linux, as GET /defaults reports them.
export const defaultsFixture: Defaults = {
	udp: { idle: 60 },
	ip: {},
	tun: {
		name: 'jumpway',
		addresses: ['198.18.0.1/30', 'fd00:6a77:7761::1/64'],
		mtu: 9000,
		rules: ['pass->@reserved,@local,@no_proxy', 'tcp', 'udp'],
		stack: 'gvisor'
	},
	tproxy: {
		backend: 'iptables',
		rules: ['udp->53', 'tcp->53', 'pass->@reserved,@local,@no_proxy', 'tcp', 'udp']
	},
	fake_ip: fakeIPDefaults
};

// The compatibility options JumpWay has, as GET /compatibility lists them: tailscale, off as by default.
export const compatibilityFixture: CompatibilityOption[] = [
	{
		name: 'tailscale',
		default: false,
		enabled: false,
		tun_rules: ['pass->@tailscale'],
		sets: { tailscale: ['100.64.0.0/10', 'fd7a:115c:a1e0::/48'] },
		tunnel: true
	}
];

// Every field empty: the defaults.
export const ipLocationFixture: IPLocation = {};

// No default set, each field absent as the server leaves an empty one out: what names no rule of its own downloads
// directly, and what sets no interval is downloaded again every day.
export const defaultSettingsFixture: DefaultSettings = {};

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

// The nodes the hops can name: none of the config, the SSH config off, as a config without them.
export const nodesFixture: Nodes = {
	nodes: [],
	ssh_config: {},
	ssh_path: '/home/demo/.ssh/config',
	ssh_nodes: [],
	users: {}
};

// The lists the routing of the rules matches by: one gathering a download in a format of its own
// and a file whose format the content tells, with a manual entry besides, and one of manual entries
// alone.
export const listsFixture: Lists = [
	{
		name: 'gfw',
		entries: ['extra.example'],
		sources: [
			{ url: 'https://lists.example/gfwlist.txt', format: 'autoproxy' },
			{ file: './lists/more.txt' }
		]
	},
	{ name: 'mine', entries: ['example.com', 'keyword:ads', '10.0.0.0/8'] }
];

// How those lists run, as GET /lists/status tells it: sorted by name.
export const listStatusFixture: ListStatus[] = [
	{
		name: 'gfw',
		entries: 4475,
		sources: [
			{
				entries: 4472,
				ignored: 2,
				skipped: 1,
				format: 'autoproxy',
				updated: '2026-12-18T08:00:00Z'
			},
			{ entries: 2, format: 'text', updated: '2026-12-18T08:00:00Z' }
		]
	},
	{ name: 'mine', entries: 3 }
];

// The country codes of ISO 3166-1 alpha-2, as the server offers them for the kind geoip.
const COUNTRIES = (
	'ad ae af ag ai al am ao aq ar as at au aw ax az ba bb bd be bf bg bh bi bj bl bm bn bo bq ' +
	'br bs bt bv bw by bz ca cc cd cf cg ch ci ck cl cm cn co cr cu cv cw cx cy cz de dj dk dm ' +
	'do dz ec ee eg eh er es et fi fj fk fm fo fr ga gb gd ge gf gg gh gi gl gm gn gp gq gr gs ' +
	'gt gu gw gy hk hm hn hr ht hu id ie il im in io iq ir is it je jm jo jp ke kg kh ki km kn ' +
	'kp kr kw ky kz la lb lc li lk lr ls lt lu lv ly ma mc md me mf mg mh mk ml mm mn mo mp mq ' +
	'mr ms mt mu mv mw mx my mz na nc ne nf ng ni nl no np nr nu nz om pa pe pf pg ph pk pl pm ' +
	'pn pr ps pt pw py qa re ro rs ru rw sa sb sc sd se sg sh si sj sk sl sm sn so sr ss st sv ' +
	'sx sy sz tc td tf tg th tj tk tl tm tn to tr tt tv tw tz ua ug um us uy uz va vc ve vg vi ' +
	'vn vu wf ws ye yt za zm zw '
)
	.trim()
	.split(' ');

// What GET /routing answers: the kinds of condition and the list formats the server has
// registered, sorted by name as it sorts them.
export const routingFixture: Routing = {
	kinds: [
		{ name: 'asn' },
		{ name: 'domain', sniffs: true },
		{ name: 'geoip', values: ['private', ...COUNTRIES] },
		{ name: 'ip' },
		{ name: 'list', sniffs: true },
		{ name: 'network', values: ['tcp', 'udp'] },
		{ name: 'port' },
		{ name: 'process' },
		{
			name: 'protocol',
			values: ['tls', 'http', 'http2', 'ssh', 'socks4', 'socks5', 'quic', 'unknown'],
			sniffs: true
		},
		{ name: 'source' }
	],
	actions: ['direct', 'reject'],
	formats: [
		{ name: 'abp' },
		// Takes the options of every format, for the one the content tells.
		{ name: 'auto', options: ['tag'] },
		{ name: 'autoproxy' },
		// One the interface has no name for, as a format registered later: it shows by its own name,
		// with the options it takes.
		{ name: 'dat', options: ['tag'] },
		{ name: 'text' }
	],
	default_format: 'auto',
	default_update_interval: '24h0m0s',
	min_update_interval: '1h0m0s',
	cache_dir: '/home/demo/.jumpway/cache/lists'
};
