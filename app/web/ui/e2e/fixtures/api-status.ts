import type { RuleStatus, Status } from '../../src/lib/types.ts';

// What GET /apis/configs/status answers: the runtime of the app and of each rule.

// Backend errors echo proxy URLs verbatim; the UI must show these masked and never the secret.
export const LEAKY_URL = 'socks5://review-user:review-secret@host:bad';
export const LEAKY_SSH_URL = 'ssh://ops:review-secret@edge.example:22';
export const SECRET = 'review-secret';

export const statusFixture: Status = {
	address: '127.0.0.1:1088',
	running: true,
	error: `rules[3].forward.way[0]: invalid proxy URL "${LEAKY_URL}": parse "${LEAKY_URL}": invalid port ":bad" after host (e.g. socks5://host:1080)`,
	rules: [
		{ name: 'office', address: '127.0.0.1:18097', remote: false, running: true },
		{
			name: 'mirror',
			address: '127.0.0.1:18098',
			target: '10.0.0.5:5432',
			remote: false,
			running: true
		},
		{
			name: 'db-tunnel',
			address: '0.0.0.0:18099',
			target: '127.0.0.1:5432',
			remote: true,
			running: false,
			attempt: 3,
			error: `listen through "${LEAKY_SSH_URL}": ssh: handshake failed: dial tcp 203.0.113.9:22: connection refused`
		},
		{ name: 'lab', address: '127.0.0.1:18100', remote: false, running: false }
	]
};

// office's status entry while the TUN runs through it: the runtime names the interface.
export const tunStatusFixture: RuleStatus = {
	name: 'office',
	address: '127.0.0.1:18097',
	remote: false,
	running: true,
	tun: 'utun5'
};

// office's status entry while the TPROXY entry runs through it: the runtime names the packet filter backend.
export const tproxyStatusFixture: RuleStatus = {
	name: 'office',
	address: '127.0.0.1:18097',
	remote: false,
	running: true,
	tproxy: 'iptables'
};

// The proxy modes as JumpWay offers them on a desktop, over the enabled proxy rules that run on
// this machine: office alone (lab is disabled, mirror and db-tunnel are port forwards). The system
// proxy runs from it, and the TPROXY entry, still starting.
export const modesFixture: NonNullable<Status['modes']> = {
	system_proxy: { supported: true, rule: 'office', rules: ['office'] },
	tun: { supported: true, rules: ['office'] },
	tproxy: { supported: true, rule: 'office', rules: ['office'] }
};
