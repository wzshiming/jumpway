import type {
	Address,
	Defaults,
	DNS,
	FakeIP,
	GeoSources,
	IP,
	IPLocation,
	NoProxy,
	CompatibilityOption,
	PrivilegedStatus,
	RawConfig,
	SystemHosts,
	TPROXY,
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
		mtu: 1500,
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
