import type { compatibility as en } from '../en/compatibility';

export const compatibility = {
	'settingsSection.compatibility': '兼容',
	compatibilityIntro:
		'让 TUN 和 TPROXY 与另一个调整本机网络的程序（如 VPN）共存的兼容项。开启的兼容项会把它的规则排在 TUN 和 TPROXY 的规则之前（无论这些规则是什么），添加可供规则引用的集合，并可让其 VPN 隧道的 UDP 离开捕获，而不经由规则的代理链。',
	compatibilityOptions: '兼容项',
	compatibilityNone: '此版本的 JumpWay 没有兼容项。',
	compatibilityDefaultOn: '默认开启',
	compatibilityDefaultOff: '默认关闭',
	compatibilityTUNRules: '排在最前的 TUN 规则：{rules}',
	compatibilityTPROXYRules: '排在最前的 TPROXY 规则：{rules}',
	compatibilitySets: '集合：{sets}',
	compatibilityTunnel: '其 VPN 隧道离开捕获。',
	'compatibility.tailscale': 'Tailscale',
	'compatibility.tailscale.help':
		'无论 TUN 规则如何，都放行 Tailscale 的网段 100.64.0.0/10 和 fd7a:115c:a1e0::/48（集合 @tailscale），并让 Tailscale 发往对端的 WireGuard 和 disco UDP 从本机直接发出，而不经由规则的代理链，使 TUN 或 TPROXY 开启时 Tailscale 仍能正常工作。'
} satisfies Record<keyof typeof en, string>;
