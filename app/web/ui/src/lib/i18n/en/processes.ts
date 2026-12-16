// Processes and the route of their sockets.
export const processes = {
	processes: 'Processes',
	processName: 'Name',
	pid: 'PID',
	sockets: 'Sockets',
	user: 'User',
	executable: 'Executable',
	route: 'Route',
	jumpwayProcess: 'JumpWay',
	allProcesses: 'All processes',
	processesDirect: 'Bypassing JumpWay',
	processesProxied: 'Using JumpWay',
	processesListening: 'Listening on ports',
	processCount: '{count} processes',
	filteredProcesses: '{count} of {total} processes',
	noProcesses: 'No processes with network sockets are visible.',
	noSockets: 'No sockets',
	unattributedTitle: '{count} sockets belong to processes JumpWay cannot inspect.',
	unattributedHint:
		'They are usually other users\u2019 processes. Run JumpWay as administrator (root) to see them.',
	viaRule: 'via {rule}',
	'socketRoute.proxied': 'Proxied',
	'socketRoute.jumpway': 'To JumpWay',
	'socketRoute.direct': 'Direct',
	'socketRoute.local': 'Local',
	'socketRoute.listen': 'Listening',
	'socketRoute.self': 'JumpWay\u2019s own',
	'help.socketRoute.proxied':
		'Proxied: a connection a rule is carrying right now, made to a JumpWay listener or captured by the TUN or TPROXY entry, including a UDP socket whose datagrams it captures; the rule and target are shown beside it.',
	'help.socketRoute.jumpway':
		'To JumpWay: a connection to a JumpWay listener, or one the TUN or TPROXY captured, that no rule connection matches yet, such as this page or one whose rule is still dialing.',
	'help.socketRoute.direct':
		'Direct: a connection to another machine that does not go through JumpWay.',
	'help.socketRoute.local': 'Local: a connection to another service on this machine.',
	'help.socketRoute.listen':
		'Listening: a TCP port waiting for connections, or a UDP socket with no fixed peer.',
	'help.socketRoute.self':
		'JumpWay\u2019s own: a connection JumpWay itself made or accepted, such as to a proxy or from a client.',
	'help.page.processes':
		'Every process on this machine with TCP or UDP sockets, and whether each connection goes through JumpWay. Processes with direct connections are reaching the network without it. Refreshed every two seconds while the page is open.'
};
