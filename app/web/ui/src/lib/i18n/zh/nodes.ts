// 节点：规则的跳板节点按名字使用的代理服务器。
export const nodes = {
	'page.nodes': '节点',
	'nodes.intro':
		'按名字配置的代理服务器，规则的跳板节点可以用名字代替 URL：经过同一台服务器的规则共用它，改它的 URL 只需改一处。一个节点有多个条目时，使用它的跳板节点在这些条目之间负载均衡。',
	'nodes.entries': '条目',
	'nodes.entriesHint':
		'与跳板节点的写法相同：每项是代理 URL，例如 socks5://user:pass@host:1080，或另一个节点的名字（包含它的所有 URL）。使用这个节点的跳板节点在它们之间负载均衡。',
	'nodes.entrySelf': '节点不能引用自己。',
	'nodes.hopNode': '节点：{urls}',
	'nodes.empty': '还没有节点。跳板节点仍可直接填写代理 URL。',
	'nodes.add': '添加节点',
	'nodes.delete': '删除节点',
	'nodes.title': '节点 {number}',
	'nodes.name': '名称',
	'nodes.nameHint': '跳板节点用这个名字引用它。不能包含空格、":"、"/" 或 "|"。',
	'nodes.usedBy': '使用它的规则',
	'nodes.usedByHint': '重命名会同步到这些规则的跳板节点；被使用时不能删除。',
	'nodes.nameEmpty': '请输入名称。',
	'nodes.nameInvalid': '不能包含空格、":"、"/" 或 "|"。',
	'nodes.nameTaken': '已有同名节点。',
	'nodes.ssh': '从 SSH 配置加载',
	'nodes.sshEnabled': '把 SSH 配置中的主机加载为节点',
	'nodes.sshHint':
		'其中每个不含通配符的 Host 都是同名节点，以 ssh://user@hostname:port 及其 IdentityFile 私钥连接；Host *、Include 和 ssh 默认尝试的私钥都与 ssh 的行为一致。上面有同名节点时以上面的为准。不使用 ProxyJump、Match 和带密码的私钥。',
	'nodes.sshFile': '文件',
	'nodes.sshFileHint': '留空读取 ~/.ssh/config；相对路径位于 ~/.ssh 下。',
	'nodes.sshNodes': '已加载的主机',
	'nodes.sshNone': '{file} 中没有加载到主机。',
	'nodes.sshSave': '保存后加载主机。',
	'nodes.sshError': '无法读取 SSH 配置：{error}',
	'nodes.tag.node': '节点',
	'nodes.tag.ssh': 'ssh',
	'nodes.hopPlaceholder': 'socks5://user:pass@host:1080，或节点名',
	'nodes.hopPick': '选择节点',
	'nodes.hopPickNone': '还没有节点：请在“节点”页面添加。',
	'nodes.hopUnknown': '没有这个名字的节点，且未包含协议（例如 socks5://host:1080）。'
};
