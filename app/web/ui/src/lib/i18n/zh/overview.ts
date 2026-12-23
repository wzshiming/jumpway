import type { overview as en } from '../en/overview';

export const overview = {
	rulesConfigured: '共 {total} 条',
	stateCount: '{state} {count}',
	retryingLabel: '重试中',
	connectionsTotal: '累计 {total}',
	sinceTime: '自 {time} 起',
	activeConnections: '活动连接',
	currentRate: '当前速率',
	totalTraffic: '累计流量',
	edit: '编辑',
	disabled: '已禁用',
	modes: '代理模式',
	systemProxy: '系统代理',
	transparentProxy: '透明代理',
	modeOff: '关闭',
	modeOn: '已开启',
	modeStarting: '启动中',
	modeFailed: '未运行',
	modeTurnOn: '通过此规则开启 {mode}',
	modeTurnOff: '{mode}：{state}。点击关闭。',
	modeSwitchFailed: '无法切换 {mode}：{error}'
} satisfies Record<keyof typeof en, string>;
