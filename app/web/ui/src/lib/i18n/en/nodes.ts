// The nodes, the proxy servers by name that the hops of the rules name.
export const nodes = {
	'page.nodes': 'Nodes',
	'nodes.intro':
		'Proxy servers by name that a hop of a rule names in place of a URL: rules that go through one server share it, and a change of its URL is one change. A node with several entries balances the hop that names it across them.',
	'nodes.entries': 'Entries',
	'nodes.entriesHint':
		'One per line: a proxy URL, e.g. socks5://user:pass@host:1080, or the name of another node to take in its URLs. A hop that names this node balances across them all.',
	'nodes.entriesEmpty': 'Enter a proxy URL or the name of a node.',
	'nodes.entryNoScheme': 'Every URL needs its scheme (e.g. socks5://host:1080).',
	'nodes.entryUnknown':
		'A line names no node: write a proxy URL with its scheme or the name of a node.',
	'nodes.entrySelf': 'A node cannot name itself.',
	'nodes.buildEntry': 'Build a proxy URL',
	'nodes.hopNode': 'Node: {urls}',
	'nodes.include': 'Take in',
	'nodes.empty': 'No nodes yet. Hops can still list proxy URLs of their own.',
	'nodes.add': 'Add node',
	'nodes.delete': 'Delete node',
	'nodes.title': 'Node {number}',
	'nodes.name': 'Name',
	'nodes.nameHint': 'A hop names the node by it. No spaces, ":", "/" or "|".',
	'nodes.usedBy': 'Named by',
	'nodes.usedByHint':
		'Renaming it renames it in their hops; it cannot be deleted while they name it.',
	'nodes.nameEmpty': 'Enter a name.',
	'nodes.nameInvalid': 'No spaces, ":", "/" or "|".',
	'nodes.nameTaken': 'Another node has this name.',
	'nodes.ssh': 'From the SSH config',
	'nodes.sshEnabled': 'Load the hosts of the SSH config as nodes',
	'nodes.sshHint':
		'Each Host it names without a pattern is a node by that name, reached as ssh://user@hostname:port with its IdentityFile keys; Host *, Include and the keys ssh tries by default count as for ssh. A node above with the same name takes its place. ProxyJump, Match and keys with a passphrase are not used.',
	'nodes.sshFile': 'File',
	'nodes.sshFileHint': 'Empty reads ~/.ssh/config; a relative path is under ~/.ssh.',
	'nodes.sshNodes': 'Hosts loaded',
	'nodes.sshNone': 'No host is loaded from {file}.',
	'nodes.sshSave': 'Save to load the hosts.',
	'nodes.sshError': 'The SSH config could not be read: {error}',
	'nodes.tag.node': 'node',
	'nodes.tag.ssh': 'ssh',
	'nodes.hopPlaceholder': 'socks5://user:pass@host:1080, or a node',
	'nodes.hopPick': 'Choose a node',
	'nodes.hopPickNone': 'No nodes yet: add them on the Nodes page.',
	'nodes.hopUnknown': 'No node has this name, and it has no scheme (e.g. socks5://host:1080).'
};
