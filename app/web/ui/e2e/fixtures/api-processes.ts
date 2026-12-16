import type { ProcessCounts, ProcessReport } from '../../src/lib/types.ts';

// What GET /apis/processes answers.

const counts = (partial: Partial<ProcessCounts>): ProcessCounts => ({
	proxied: 0,
	jumpway: 0,
	direct: 0,
	local: 0,
	listen: 0,
	self: 0,
	...partial
});

// As /apis/processes orders them: JumpWay first, then by name.
export const processesFixture: ProcessReport = {
	unattributed: 3,
	processes: [
		{
			pid: 4000,
			name: 'jumpway',
			exe: '/usr/local/bin/jumpway',
			user: 'alice',
			self: true,
			counts: counts({ listen: 2, self: 2 }),
			sockets: [
				{ proto: 'tcp', family: 4, state: 'LISTEN', local: '127.0.0.1:1088', route: 'listen' },
				{ proto: 'tcp', family: 4, state: 'LISTEN', local: '127.0.0.1:18097', route: 'listen' },
				{
					proto: 'tcp',
					family: 4,
					state: 'ESTABLISHED',
					local: '10.0.0.2:40000',
					remote: '203.0.113.9:22',
					route: 'self'
				},
				{
					proto: 'tcp',
					family: 4,
					state: 'ESTABLISHED',
					local: '127.0.0.1:18097',
					remote: '127.0.0.1:50001',
					route: 'self'
				}
			]
		},
		{
			pid: 4242,
			name: 'curl',
			exe: '/usr/bin/curl',
			user: 'alice',
			counts: counts({ proxied: 1 }),
			sockets: [
				{
					proto: 'tcp',
					family: 4,
					state: 'ESTABLISHED',
					local: '127.0.0.1:50001',
					remote: '127.0.0.1:18097',
					route: 'proxied',
					connection: { id: 1, rule: 'office', target: 'example.com:443' }
				}
			]
		},
		{
			pid: 5100,
			name: 'electron-app',
			// A macOS helper: far longer than the header has room for.
			exe: '/Applications/Electron App.app/Contents/Frameworks/Electron App Helper (Renderer).app/Contents/MacOS/Electron App Helper (Renderer)',
			user: 'alice',
			counts: counts({ direct: 2, listen: 1 }),
			sockets: [
				{
					proto: 'tcp',
					family: 6,
					state: 'ESTABLISHED',
					local: '[2001:db8::2]:50100',
					remote: '[2001:db8::99]:443',
					route: 'direct'
				},
				{
					proto: 'udp',
					family: 4,
					local: '10.0.0.2:50101',
					remote: '198.51.100.53:53',
					route: 'direct'
				},
				{ proto: 'udp', family: 4, local: '0.0.0.0:5353', route: 'listen' }
			]
		},
		{
			pid: 300,
			name: 'nginx',
			counts: counts({ listen: 1, local: 1 }),
			sockets: [
				{
					proto: 'tcp',
					family: 6,
					state: 'ESTABLISHED',
					local: '[::1]:50007',
					remote: '[::1]:6379',
					route: 'local'
				},
				{ proto: 'tcp', family: 4, state: 'LISTEN', local: '0.0.0.0:80', route: 'listen' }
			]
		}
	]
};
