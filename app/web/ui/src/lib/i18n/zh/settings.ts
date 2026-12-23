import type { settings as en } from '../en/settings';

export const settings = {
	webUI: '网页界面地址',
	'settingsSection.webUI': 'Web UI',
	'settingsSection.language': '语言',
	'settingsSection.startup': '开机启动',
	'settingsSection.ip': 'IP',
	'settingsSection.noProxy': '不走代理',
	'settingsSection.systemProxy': '系统代理',
	'settingsSection.udp': 'UDP',
	'settingsSection.dns': 'DNS',
	'settingsSection.fakeIP': 'Fake IP',
	'settingsSection.transparentProxy': '透明代理',
	'settingsSection.tun': 'TUN',
	'settingsSection.tproxy': 'TPROXY',
	'settingsSection.ipLocation': 'IP 归属地',
	'settingsSection.defaults': '默认设置',
	'settingsSection.authorization': '管理员授权',
	languageIntro:
		'托盘菜单和本 Web UI 使用的语言，保存在配置文件中。跟随系统时使用 JumpWay 所在系统的语言。',
	languageFollowSystem: '跟随系统',
	languageSystemIs: '系统语言为 {language}',
	startupIntro:
		'JumpWay 是否自行启动：在 macOS 上作为登录项，于登录时启动；在 Linux 和 Windows 上作为系统服务，于开机时启动，安装或移除需要管理员权限。托盘菜单的“开机启动”切换的是同一项。',
	startupEnabled: '开机启动 JumpWay',
	startupEnabledHint: '打开时安装启动 JumpWay 的服务，关闭时移除它。保存后立即生效。',
	startupUnsupported: '此系统没有可用来开机启动 JumpWay 的服务管理器。',
	dnsGroupsEmpty: '尚无 DNS：TUN 和 TPROXY 询问查询原本发往的服务器，规则把域名交给其代理解析。',
	dnsGroupName: '名称',
	dnsGroupDefault: '默认',
	dnsGroupServersPlaceholder: '被捕获查询原本发往的服务器',
	dnsGroupUnnamed: '未命名',
	dnsGroupServersHelp:
		'每行一个，按顺序询问，一个失败时尝试下一个：IP[:port] 或 udp://IP[:port] 为 DNS over UDP，tcp://host[:port] 为 DNS over TCP，tls://host[:port] 为 DNS over TLS（可加 ?sni=名称 按其他名称校验证书）。以名称给出的服务器主机，由查询所走的路径解析。留空则经 TCP 询问被捕获查询原本发往的服务器；规则不能选择这样的 DNS。',
	dnsGroupViaHelp:
		'发往服务器的查询走哪条路径：使用该组的规则的出口链路、本机，或某条代理规则的出口链路（流量计入该规则）。经链路询问 UDP 服务器时，链路须能承载 UDP。',
	dnsGroupIdleHelp: '一次解析等待服务器的秒数，超时即失败；留空为 10。',
	dnsGroupAdd: '添加 DNS',
	dnsGroupRemove: '删除 DNS {name}',
	'systemProxy.intro':
		'通过托盘或规则卡片把系统代理指向本机 HTTP 代理规则时如何设置系统代理，以及托盘“复制代理命令”为这类规则复制的内容。关闭系统代理时恢复系统原有的设置。',
	'systemProxy.protocols': '设置的代理',
	'systemProxy.protocolsHelp':
		'设为该规则的系统代理类型。只有同时提供 SOCKS5 的规则才会设置 SOCKS；macOS 没有 FTP 代理。未选的类型保持系统原有设置，除非开启“只保留这里的设置”。默认：HTTP 和 HTTPS。',
	'systemProxy.protocolsEmpty': '至少选择一种代理。',
	'systemProxy.bypass': '把“不走代理”写入系统',
	'systemProxy.bypassHelp':
		'系统代理开启期间，用“不走代理”中的主机和网段替换系统自身的绕过列表。Windows 不支持 CIDR：IPv4 网段会写成通配符（如 192.168.0.0/16 写成 192.168.*），域名连同其子域名写入，并加上 <local>；IPv6 网段和需要超过 16 个通配符的网段会被略过。',
	'systemProxy.pac': 'PAC 地址',
	'systemProxy.pacHelp':
		'系统代理开启期间设置的代理自动配置文件 URL，例如 http://{address}/proxy.pac，其中 {address}、{host} 和 {port} 代表规则的地址、主机和端口。留空则保持系统原有设置。',
	'systemProxy.pacInvalid': '请输入完整的 URL，例如 http://host/proxy.pac。',
	'systemProxy.autoDetect': '自动检测',
	'systemProxy.autoDetectHelp':
		'系统代理开启期间开启代理自动检测（WPAD）。Linux 桌面只会使用代理、PAC 和自动检测中的一种，按此顺序优先。',
	'systemProxy.exclusive': '只保留这里的设置',
	'systemProxy.exclusiveHelp':
		'系统代理开启期间，关闭这里未设置的所有系统代理设置：其他代理、PAC、自动检测和绕过列表。关闭系统代理时恢复。',
	'systemProxy.commands': '复制代理命令',
	'systemProxy.commandsHelp':
		'托盘“复制代理命令”中的各项，每项包括名称和要复制的命令，按此顺序列出。命令中的 {address} 代表规则的地址，{host} 代表其主机，{port} 代表其端口，{no_proxy} 代表逗号分隔的“不走代理”列表，{pac} 代表 PAC 地址。没有任何项时，托盘提供默认的各项。',
	'systemProxy.commandName': '名称',
	'systemProxy.commandText': '命令',
	'systemProxy.commandNameOf': '命令 {index} 的名称',
	'systemProxy.commandTextOf': '{name} 的命令',
	'systemProxy.commandRemove': '删除命令 {name}',
	'systemProxy.commandAdd': '添加命令',
	'systemProxy.commandsNone': '没有命令：托盘提供默认的各项。',
	'systemProxy.commandNameEmpty': '请输入名称。',
	'systemProxy.commandEmpty': '请输入命令。',
	'systemProxy.commandsDuplicate': '该名称已被使用。',
	'systemProxy.bypassLink': '编辑“不走代理”列表',
	'systemProxy.linuxPrecedence':
		'在 Linux 上，桌面只使用代理、PAC 和自动检测中的一种，且代理优先：这里设置的 PAC 和自动检测不会生效。',
	'systemProxy.insert': '插入',
	'systemProxy.insertPlaceholder': '插入 {placeholder}',
	'systemProxy.unknownPlaceholders': '未知的占位符 {names}：将按原样复制。',
	'systemProxy.previewRule': '预览所用规则',
	'systemProxy.previewNone': '添加一条本机 HTTP 代理规则后，即可预览命令复制出的内容。',
	'systemProxy.previewOf': '{name} 复制出的内容',
	noProxyIntro: '这里列出的地址由本机直接访问，不经过任何规则的代理。',
	ipIntro:
		'JumpWay 对 TUN 和 TPROXY 捕获的流量使用哪些 IP 协议族。UDP、DNS、TUN 和 TPROXY 都以此为准：只保留一种时，另一种不会被捕获和解析。',
	ipFamilyFollows: '按{link}，这里只使用 {family}。',
	ipFamilyFollowsLink: 'IP 设置',
	captureIntro:
		'在托盘菜单或“规则”页的规则卡片上开启透明代理后，本机所有应用的流量都会经由选定的规则发出，应用无需设置代理。它通过 TUN（虚拟网卡）、TPROXY（系统防火墙）或两者一起捕获流量，分工见“透明代理”设置。这里的选项用于调整各自捕获哪些流量。',
	webUIHint: '本页面和 REST API 的地址。此处应使用本机地址。',
	noProxy: '不走代理',
	hostsCIDRs: '主机 / CIDR',
	fromEnv: '从环境变量读取',
	fromFiles: '从文件或 URL 读取',
	listHint: '不走代理的主机、域名或 CIDR，每行一项。',
	envHint: '每行一个环境变量名；变量值为逗号分隔的不走代理列表。',
	filesHint: '每行一个文件路径或 URL；每个来源的内容为每行一项的不走代理列表。',
	yamlSource: 'YAML 配置',
	defaultOption: '默认（{choice}）',
	defaultsIntro: '各项选择“默认”时跟随这里的设置。在某项自身处另行选择的，以其自身的选择为准。',
	defaultsDownloadHint:
		'IP 归属地数据库、列表的 URL 来源和 DNS 的 URL hosts 文件未选择自己的规则时跟随此项。经由规则时，下载走该规则的转发链路（含其分流规则），规则未启用也可以，流量计入该规则；直连遵循 HTTP(S)_PROXY。',
	defaultsIntervalHint:
		'列表的 URL 来源和 DNS 的 URL hosts 文件未设置自己的更新频率时跟随此项。IP 归属地数据库保持各自的更新周期。',
	downloadThrough: '下载方式',
	downloadThroughHint:
		'经由规则时，下载走该规则的转发链路（含其分流规则），规则未启用也可以，流量计入该规则；直连遵循 HTTP(S)_PROXY；“默认”跟随“设置 › 默认设置”。',
	downloadDirectly: '直连',
	downloadThroughRule: '经由规则 {rule}',
	authorizationIntro:
		'透明代理开启期间，承载流量的进程需要管理员权限；除非 JumpWay 本身已有该权限，否则由系统的特权服务运行它。首次开启透明代理时，JumpWay 会安装该服务，只需一次管理员授权；之后启动不再询问，重启 JumpWay 或电脑后依然有效。该进程异常退出时由系统重新启动，JumpWay 没有运行时也是如此。关闭透明代理后，不留下该服务的进程。开启或关闭透明代理会更换该进程：已有连接会断开，统计重新开始。',
	privilegedService: '特权服务',
	privilegedInstall: '安装特权服务',
	privilegedInstallHint:
		'透明代理需要该服务：开启透明代理时 JumpWay 会自动安装。安装和卸载都需要管理员授权。卸载前请先关闭透明代理。',
	privilegedListening: '已安装，需要时运行',
	privilegedNotListening: '已安装，未就绪',
	privilegedNotInstalled: '未安装',
	privilegedUnsupported: '此系统不支持特权服务。',
	privilegedElevated: 'JumpWay 本身以管理员权限运行，打开 TUN 和 TPROXY 入口不需要该服务。',
	privilegedRemoveTitle: '卸载特权服务？',
	privilegedRemoveMessage:
		'下次开启透明代理时，JumpWay 会重新安装它，并请求管理员授权。卸载本身可能需要现在授权。',
	privilegedRemove: '卸载',
	privilegedRemoved: '特权服务已卸载。',
	privilegedInstalled: '特权服务已安装。'
} satisfies Record<keyof typeof en, string>;
