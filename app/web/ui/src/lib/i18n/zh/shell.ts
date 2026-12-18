import type { shell as en } from '../en/shell';

export const shell = {
	resources: '相关链接',
	apiDocs: 'API 文档',
	pprof: 'pprof',
	github: 'GitHub',
	overview: '概览',
	rules: '规则',
	navigation: '导航',
	openNavigation: '打开导航',
	closeNavigation: '关闭导航',
	collapseSidebar: '收起侧边栏',
	expandSidebar: '展开侧边栏',
	preferences: '偏好设置',
	configure: '配置',
	observe: '监控',
	runtime: '运行状态',
	language: '语言',
	english: 'English',
	chinese: '中文',
	theme: '主题',
	themeSystem: '跟随系统',
	themeLight: '浅色',
	themeDark: '深色',
	skipToContent: '跳到主要内容',
	// Page labels: navigation, headings, document titles and links to a page
	'page.overview': '规则',
	'page.stats': '规则流量',
	'page.hosts': '代理服务器',
	'page.targets': '访问目标',
	'page.connections': '活动连接',
	'page.processes': '本机进程',
	'page.yaml': '配置文件',
	// 页面标题下的一句话说明
	'desc.page.overview':
		'每条规则在本机开放一个端口。把应用的代理设为这个端口，它的连接就会经由规则配置的代理发出。',
	'desc.page.stats': '每条规则传输了多少数据，以及其中各代理和目标的情况。',
	'desc.page.hosts': '规则所经过的代理服务器，以及它们的流量、延迟和失败次数。',
	'desc.page.targets': '经由规则访问过的网站和地址，以及本机程序直连的地址。',
	'desc.page.connections': '当前打开的连接，以及每条连接实际经过的路线。',
	'desc.page.processes': '本机使用网络的程序，以及它们的连接是否经过 JumpWay。',
	'desc.page.yaml': '以 YAML 查看和编辑完整配置，用于表单未覆盖的选项。保存后立即生效。'
} satisfies Record<keyof typeof en, string>;
