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
	hopCount: '{count} 个节点',
	hopCountOne: '1 个节点',
	routeEntryLocal: '在本机监听',
	routeEntryRemote: '在 {host} 上监听',
	routeEntryVirtual: '在虚拟通道上监听',
	routeListenChain: '监听链路',
	routeExitChain: '出口链路',
	routeTarget: '目标',
	routeTargetProxy: '目标由客户端指定',
	routeTargetVirtual: '转入虚拟通道',
	routeAnyTarget: '任意 host:port',
	disabled: '已禁用'
} satisfies Record<keyof typeof en, string>;
