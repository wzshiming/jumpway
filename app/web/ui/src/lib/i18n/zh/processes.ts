import type { processes as en } from '../en/processes';

export const processes = {
	processes: '进程',
	processName: '名称',
	pid: 'PID',
	sockets: 'Socket',
	user: '用户',
	executable: '可执行文件',
	route: '路径',
	jumpwayProcess: 'JumpWay',
	allProcesses: '全部进程',
	processesDirect: '绕过 JumpWay',
	processesProxied: '经过 JumpWay',
	processesListening: '有监听端口',
	processCount: '{count} 个进程',
	filteredProcesses: '{count} / {total} 个进程',
	noProcesses: '看不到持有网络 socket 的进程。',
	noSockets: '没有 socket',
	unattributedTitle: '有 {count} 个 socket 属于 JumpWay 无权查看的进程。',
	unattributedHint: '这些通常是其他用户的进程。以管理员（root）身份运行 JumpWay 即可看到。',
	viaRule: '经 {rule}',
	'socketRoute.proxied': '代理',
	'socketRoute.jumpway': '连到 JumpWay',
	'socketRoute.direct': '直连',
	'socketRoute.local': '本机',
	'socketRoute.listen': '监听',
	'socketRoute.self': 'JumpWay 自身',
	'help.socketRoute.proxied':
		'代理：正由某条规则转发的连接，或是连到 JumpWay 监听端口，或是被 TUN 或 TPROXY 捕获，包括其数据报被捕获的 UDP socket；旁边显示规则和目标。',
	'help.socketRoute.jumpway':
		'连到 JumpWay：连到 JumpWay 监听端口、或被 TUN/TPROXY 捕获，但还没有对应规则连接的连接，例如本页面或规则仍在拨号的连接。',
	'help.socketRoute.direct': '直连：不经过 JumpWay、直接连到其他机器的连接。',
	'help.socketRoute.local': '本机：连到本机其他服务的连接。',
	'help.socketRoute.listen': '监听：等待连接的 TCP 端口，或没有固定对端的 UDP socket。',
	'help.socketRoute.self': 'JumpWay 自身：JumpWay 自己发起或接受的连接，例如连向代理或来自客户端。',
	'help.page.processes':
		'本机所有持有 TCP 或 UDP socket 的进程，以及每条连接是否经过 JumpWay。有直连的进程在绕过 JumpWay 访问网络。页面打开期间每两秒刷新一次。'
} satisfies Record<keyof typeof en, string>;
