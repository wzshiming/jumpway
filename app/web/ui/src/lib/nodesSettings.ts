import type { MessageKey } from './i18n.svelte';
import { list } from './list';
import { NODE_NAME_FORBIDDEN } from './nodes';
import type { Nodes, NodesChange } from './types';

// The nodes as the nodes page edits them: each a server by its URL or a group of nodes, and the SSH
// config more are loaded from.

export type NodeKind = 'url' | 'group';

export interface NodeDraft {
	id: number;
	// The name it is saved by, '' for a node not saved yet: a node whose name differs from it is
	// renamed, and the hops that name it follow.
	saved: string;
	name: string;
	kind: NodeKind;
	url: string;
	// The nodes of a group, each by memberKey.
	members: string[];
}

export interface NodesDraft {
	nodes: NodeDraft[];
	ssh: boolean;
	sshFile: string;
}

export interface NodeErrors {
	name?: MessageKey;
	url?: MessageKey;
	members?: MessageKey;
}

// The errors of the nodes, by NodeDraft.id.
export type NodesErrors = Record<number, NodeErrors>;

let sequence = 0;

// A member of a group is a node of the form, by its draft, which keeps it through a rename, or a
// node of the SSH config, by its name.
export const draftMember = (node: NodeDraft): string => '#' + node.id;
export const sshMember = (name: string): string => 'ssh:' + name;

export const newNodeDraft = (kind: NodeKind = 'url'): NodeDraft => ({
	id: ++sequence,
	saved: '',
	name: '',
	kind,
	url: '',
	members: []
});

export function nodesDraftFrom(stored: Nodes): NodesDraft {
	const nodes = list(stored.nodes).map((node): NodeDraft => ({
		id: ++sequence,
		saved: node.name,
		name: node.name,
		kind: node.url ? 'url' : 'group',
		url: node.url ?? '',
		members: []
	}));
	const byName = new Map(nodes.map((node) => [node.name, node]));
	list(stored.nodes).forEach((node, index) => {
		nodes[index].members = list(node.nodes).map((member) => {
			const draft = byName.get(member);
			return draft ? draftMember(draft) : sshMember(member);
		});
	});
	return {
		nodes,
		ssh: !!stored.ssh_config?.enabled,
		sshFile: stored.ssh_config?.file ?? ''
	};
}

// The name a member stands for as the draft has it now.
export function memberName(draft: NodesDraft, member: string): string {
	if (member.startsWith('ssh:')) return member.slice(4);
	const node = draft.nodes.find((node) => draftMember(node) === member);
	return node ? node.name.trim() : '';
}

// The draft as it would be written, the errors aside.
export function nodesChange(draft: NodesDraft): NodesChange {
	const renamed: Record<string, string> = {};
	const nodes = draft.nodes.map((node) => {
		const name = node.name.trim();
		if (node.saved && node.saved !== name) renamed[node.saved] = name;
		return node.kind === 'url'
			? { name, url: node.url.trim() }
			: { name, nodes: node.members.map((member) => memberName(draft, member)) };
	});
	const change: NodesChange = { nodes, ssh_config: {} };
	if (draft.ssh) change.ssh_config.enabled = true;
	if (draft.sshFile.trim()) change.ssh_config.file = draft.sshFile.trim();
	if (Object.keys(renamed).length) change.renamed = renamed;
	return change;
}

export const nodesSnapshot = (draft: NodesDraft): string => {
	const { nodes, ssh_config } = nodesChange(draft);
	return JSON.stringify({ nodes, ssh_config });
};

// Go's url.Parse scheme: a letter, then letters, digits, "+", "-" or ".", up to the colon.
const SCHEME = /^[a-z][a-z0-9+.-]*:/i;

export type NodesRead = { ok: true; change: NodesChange } | { ok: false; errors: NodesErrors };

// The draft as the server takes it, or the errors of the nodes that do not read.
export function readNodes(draft: NodesDraft): NodesRead {
	const errors: NodesErrors = {};
	const mark = (node: NodeDraft, field: keyof NodeErrors, key: MessageKey) =>
		((errors[node.id] ??= {})[field] ??= key);
	const names = new Set<string>();
	for (const node of draft.nodes) {
		const name = node.name.trim();
		if (!name) mark(node, 'name', 'nodes.nameEmpty');
		else if (NODE_NAME_FORBIDDEN.test(name)) mark(node, 'name', 'nodes.nameInvalid');
		else if (names.has(name)) mark(node, 'name', 'nodes.nameTaken');
		names.add(name);
		if (node.kind === 'url') {
			const url = node.url.trim();
			if (!url) mark(node, 'url', 'hopUrlEmpty');
			else if (!SCHEME.test(url)) mark(node, 'url', 'nodes.urlNoScheme');
		} else if (!node.members.some((member) => memberName(draft, member))) {
			mark(node, 'members', 'nodes.membersEmpty');
		}
	}
	return Object.keys(errors).length
		? { ok: false, errors }
		: { ok: true, change: nodesChange(draft) };
}

// Once saved, the nodes are saved by the names they have now.
export function markNodesSaved(draft: NodesDraft) {
	for (const node of draft.nodes) node.saved = node.name.trim();
}

// Takes a node out of the draft, and out of the groups that hold it.
export function removeNode(draft: NodesDraft, index: number): NodeDraft {
	const [node] = draft.nodes.splice(index, 1);
	const member = draftMember(node);
	for (const group of draft.nodes) group.members = group.members.filter((m) => m !== member);
	return node;
}
