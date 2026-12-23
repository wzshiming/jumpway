// Settings: sections, Web UI, language, launch at startup, No proxy, defaults, config file and authorization.
export const settings = {
	webUI: 'Web UI address',
	'settingsSection.webUI': 'Web UI',
	'settingsSection.language': 'Language',
	'settingsSection.startup': 'Launch at startup',
	'settingsSection.ip': 'IP',
	'settingsSection.noProxy': 'No proxy',
	'settingsSection.systemProxy': 'System proxy',
	'settingsSection.udp': 'UDP',
	'settingsSection.dns': 'DNS',
	'settingsSection.fakeIP': 'Fake IP',
	'settingsSection.transparentProxy': 'Transparent proxy',
	'settingsSection.tun': 'TUN',
	'settingsSection.tproxy': 'TPROXY',
	'settingsSection.ipLocation': 'IP location',
	'settingsSection.defaults': 'Defaults',
	'settingsSection.authorization': 'Authorization',
	languageIntro:
		'The language of the tray menu and of this web UI, kept in the config file. Following the system uses the language of the system JumpWay runs on.',
	languageFollowSystem: 'Follow system',
	languageSystemIs: 'The system uses {language}',
	startupIntro:
		"Whether JumpWay starts by itself: on macOS as a login item, when you log in; on Linux and Windows as a system service, when the machine starts, which takes administrator privileges to install or remove. The tray's Launch at Startup switches the same.",
	startupEnabled: 'Launch JumpWay at startup',
	startupEnabledHint:
		'On installs the service that launches JumpWay; off removes it. Saving applies it at once.',
	startupUnsupported: 'This system has no service manager to launch JumpWay at startup with.',
	dnsGroupsEmpty:
		'No DNS yet: TUN and TPROXY ask the server each query was sent to, and the rules leave their domains to their proxies.',
	dnsGroupName: 'Name',
	dnsGroupDefault: 'Default',
	dnsGroupServersPlaceholder: 'The server each captured query was sent to',
	dnsGroupUnnamed: 'unnamed',
	dnsGroupServersHelp:
		'Asked in order, one per line, the next when one fails: IP[:port] or udp://IP[:port] for DNS over UDP, tcp://host[:port] for DNS over TCP, tls://host[:port] for DNS over TLS (add ?sni=name to verify the certificate for another name). The host of a server named by a name is resolved by the way the queries take. Empty asks the server each captured query was sent to, over TCP; no rule can resolve by such a DNS.',
	dnsGroupViaHelp:
		'Which way the queries to the servers take: the exit chain of the rule that uses the group, this machine, or the exit chain of a proxy rule, whose traffic it counts towards. A server over UDP through a chain needs one that carries UDP.',
	dnsGroupIdleHelp: 'Seconds a lookup waits for the servers before it fails; empty means 10.',
	dnsGroupAdd: 'Add DNS',
	dnsGroupRemove: 'Remove DNS {name}',
	'systemProxy.intro':
		'How the system proxy is set when the tray or a rule card points it at a local HTTP proxy rule, and what Copy Proxy Command in the tray copies for such a rule. The settings the system had before are put back when the system proxy is turned off.',
	'systemProxy.protocols': 'Proxies to set',
	'systemProxy.protocolsHelp':
		'The proxies of the system set to the rule. SOCKS is set only for a rule that also serves SOCKS5; macOS has no FTP proxy. The ones left out keep what the system had, unless Use only these settings is on. Default: HTTP and HTTPS.',
	'systemProxy.protocolsEmpty': 'Choose at least one proxy.',
	'systemProxy.bypass': 'Write No proxy to the system',
	'systemProxy.bypassHelp':
		"While the system proxy is on, the hosts and networks of No proxy bypass it, in place of the system's own list. Windows takes no CIDR there: its IPv4 networks are written as wildcards, such as 192.168.* for 192.168.0.0/16, its domains with their subdomains, and <local> is added; IPv6 networks and those too wide for 16 wildcards are left out.",
	'systemProxy.pac': 'PAC URL',
	'systemProxy.pacHelp':
		"The URL of a proxy auto-config file set while the system proxy is on, such as http://{address}/proxy.pac, in which {address}, {host} and {port} stand for those of the rule. Empty keeps the system's own.",
	'systemProxy.pacInvalid': 'Enter an absolute URL, such as http://host/proxy.pac.',
	'systemProxy.autoDetect': 'Detect automatically',
	'systemProxy.autoDetectHelp':
		'Turns on the automatic detection of the proxy (WPAD) while the system proxy is on. On Linux the desktop uses one of the proxies, the PAC and the automatic detection, in that order of precedence.',
	'systemProxy.exclusive': 'Use only these settings',
	'systemProxy.exclusiveHelp':
		'While the system proxy is on, turns off every proxy setting of the system that is not set here: the other proxies, the PAC, the automatic detection and the bypass list. They are put back when it is turned off.',
	'systemProxy.commands': 'Copy Proxy Command',
	'systemProxy.commandsHelp':
		'The items of Copy Proxy Command in the tray, each a name and the command it copies, in this order. In the command {address} stands for the address of the rule, {host} for its host, {port} for its port, {no_proxy} for the No proxy list separated by commas and {pac} for the PAC URL. With no item the tray offers the default ones.',
	'systemProxy.commandName': 'Name',
	'systemProxy.commandText': 'Command',
	'systemProxy.commandNameOf': 'Name of command {index}',
	'systemProxy.commandTextOf': 'Command of {name}',
	'systemProxy.commandRemove': 'Remove command {name}',
	'systemProxy.commandAdd': 'Add command',
	'systemProxy.commandsNone': 'No command: the tray offers the default ones.',
	'systemProxy.commandNameEmpty': 'Enter a name.',
	'systemProxy.commandEmpty': 'Enter a command.',
	'systemProxy.commandsDuplicate': 'This name is already used.',
	'systemProxy.bypassLink': 'Edit the No proxy list',
	'systemProxy.linuxPrecedence':
		'On Linux the desktop uses only one of the proxies, the PAC and the automatic detection, and the proxies come first: the PAC and the automatic detection set here take no effect.',
	'systemProxy.insert': 'Insert',
	'systemProxy.insertPlaceholder': 'Insert {placeholder}',
	'systemProxy.unknownPlaceholders': 'Unknown placeholder {names}: it is copied as written.',
	'systemProxy.previewRule': 'Preview for',
	'systemProxy.previewNone': 'Add a local HTTP proxy rule to preview what the commands copy.',
	'systemProxy.previewOf': 'What {name} copies',
	noProxyIntro:
		"Addresses listed here are reached directly from this machine, never through a rule's proxies.",
	ipIntro:
		'Which IP families JumpWay uses for the traffic TUN and TPROXY capture. UDP, DNS, TUN and TPROXY follow it: keeping one family leaves the other out of what they capture and resolve.',
	ipFamilyFollows: 'Only {family} is used here, following the {link}.',
	ipFamilyFollowsLink: 'IP settings',
	captureIntro:
		"Turn on the transparent proxy from the tray menu, or on a rule's card under Rules, to send the traffic of every application on this machine through a rule, with no proxy setting in the applications. It captures through TUN, a virtual network interface, through TPROXY, the system firewall, or through both, as the Transparent proxy settings share the traffic out. These options tune what each captures.",
	webUIHint: 'Address of this page and the REST API. Only local addresses make sense here.',
	noProxy: 'No proxy',
	hostsCIDRs: 'Hosts / CIDRs',
	fromEnv: 'From environment variables',
	fromFiles: 'From files or URLs',
	listHint: 'Hosts, domains, or CIDRs that bypass the proxy, one per line.',
	envHint: 'One environment variable name per line; each holds a comma-separated bypass list.',
	filesHint: 'One file path or URL per line; each source lists one bypass entry per line.',
	yamlSource: 'Configuration YAML',
	defaultOption: 'Default ({choice})',
	defaultsIntro:
		'What the items left on Default follow. An item that chooses otherwise where it is set keeps its own choice.',
	defaultsDownloadHint:
		"Followed by the IP location databases, list-source URLs and DNS hosts-file URLs that choose no rule of their own. Through a rule, its forward way with its routes carries the download, even if the rule is not running, and the traffic counts as the rule's. Directly honors HTTP(S)_PROXY.",
	defaultsIntervalHint:
		'Followed by the list-source URLs and DNS hosts-file URLs that set no interval of their own. The IP location databases keep their own schedule.',
	// The "Download through" select of the IP location, of a URL of a list and of a hosts file of a DNS.
	downloadThrough: 'Download through',
	downloadThroughHint:
		"Through a rule, its forward way with its routes carries the download, even if the rule is not running, and the traffic counts as the rule's. Directly honors HTTP(S)_PROXY. Default follows Settings › Defaults.",
	downloadDirectly: 'Directly',
	downloadThroughRule: 'Through rule {rule}',
	authorizationIntro:
		'While the transparent proxy is on, the process that carries the traffic needs administrator privileges, so unless JumpWay has them itself, the privileged service of the system runs it. JumpWay installs the service the first time you turn the transparent proxy on, which asks for administrator authorization once; it then starts without asking, across restarts of JumpWay and of the machine. If the process fails, the system starts it again, even while JumpWay does not run. None of the service is left running once the transparent proxy is off. Turning the transparent proxy on or off replaces the process: open connections end, and the statistics begin anew.',
	privilegedService: 'Privileged service',
	privilegedInstall: 'Install the privileged service',
	privilegedInstallHint:
		'The transparent proxy needs it: JumpWay installs it by itself when you turn that on. Installing and uninstalling ask for administrator authorization. To uninstall it, turn the transparent proxy off first.',
	privilegedListening: 'Installed, runs when needed',
	privilegedNotListening: 'Installed, not ready',
	privilegedNotInstalled: 'Not installed',
	privilegedUnsupported: 'This system has no privileged service.',
	privilegedElevated:
		'JumpWay runs with administrator privileges itself, and opens the TUN and TPROXY entries without the service.',
	privilegedRemoveTitle: 'Uninstall the privileged service?',
	privilegedRemoveMessage:
		'JumpWay installs it again, asking for administrator authorization, the next time you turn the transparent proxy on. Uninstalling may ask for it now.',
	privilegedRemove: 'Uninstall',
	privilegedRemoved: 'Privileged service uninstalled.',
	privilegedInstalled: 'Privileged service installed.'
};
