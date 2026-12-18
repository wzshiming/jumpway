// Sidebar, navigation, page titles and page descriptions.
export const shell = {
	resources: 'Resources',
	apiDocs: 'API docs',
	pprof: 'pprof',
	github: 'GitHub',
	overview: 'Overview',
	rules: 'Rules',
	navigation: 'Navigation',
	openNavigation: 'Open navigation',
	closeNavigation: 'Close navigation',
	collapseSidebar: 'Collapse sidebar',
	expandSidebar: 'Expand sidebar',
	preferences: 'Preferences',
	configure: 'Configure',
	observe: 'Monitor',
	runtime: 'Runtime',
	language: 'Language',
	english: 'English',
	chinese: '中文',
	languageSystem: 'Follow system ({language})',
	languageSaveFailed: 'Could not save the language: {error}',
	theme: 'Theme',
	themeSystem: 'System',
	themeLight: 'Light',
	themeDark: 'Dark',
	skipToContent: 'Skip to content',
	// Page labels: navigation, headings, document titles and links to a page
	'page.overview': 'Rules',
	'page.stats': 'Traffic by Rule',
	'page.hosts': 'Proxy Servers',
	'page.targets': 'Destinations',
	'page.connections': 'Connections',
	'page.processes': 'Processes',
	'page.yaml': 'Config File',
	// One-line descriptions under the page titles
	'desc.page.overview':
		"Each rule opens a port on this machine. Point an application at it, and its connections go out through the rule's proxies.",
	'desc.page.stats':
		'How much each rule has carried, and how its proxies and destinations are doing.',
	'desc.page.hosts':
		'The proxy servers your rules go through, with their traffic, latency and failures.',
	'desc.page.targets':
		'The sites and addresses reached through your rules, and those programs on this machine reach directly.',
	'desc.page.connections': 'The connections open right now, and the route each one takes.',
	'desc.page.processes':
		'The programs on this machine that use the network, and whether their connections go through JumpWay.',
	'desc.page.yaml':
		'The whole configuration as YAML, for what the forms do not cover. Saving applies it at once.'
};
