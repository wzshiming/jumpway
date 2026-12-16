import type { TPROXYExplanation, TUNExplanation } from '../../src/lib/types.ts';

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
