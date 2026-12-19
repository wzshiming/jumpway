import type { MessageKey } from './i18n.svelte';
import { list } from './list';
import { isURLEntry, NODE_NAME_FORBIDDEN } from './nodes';
import type { Nodes, NodesChange } from './types';

// The nodes as the nodes page edits them, as the lists page edits lists: each a name and its
// entries, one per line, each a proxy URL or the name of another node; and the SSH config more
// are loaded from.

export interface NodeDraft {
	id: number;
	// The name it is saved by, '' for a node not saved yet: a node whose name differs from it is
	// renamed, and the hops and nodes that name it follow.
	saved: string;
	name: string;
	// One entry per line.
	entries: string;
}

export interface NodesDraft {
	nodes: NodeDraft[];
	ssh: boolean;
	sshFile: string;
}

export interface NodeErrors {
	name?: MessageKey;
	entries?: MessageKey;
}

// The errors of the nodes, by NodeDraft.id.
export type NodesErrors = Record<number, NodeErrors>;

let sequence = 0;

export const newNodeDraft = (): NodeDraft => ({ id: ++sequence, saved: '', name: '', entries: '' });

export function nodesDraftFrom(stored: Nodes): NodesDraft {
	return {
		nodes: list(stored.nodes).map((node) => ({
			id: ++sequence,
			saved: node.name,
			name: node.name,
			entries: list(node.entries).join('\n')
		})),
		ssh: !!stored.ssh_config?.enabled,
		sshFile: stored.ssh_config?.file ?? ''
	};
}

// The lines of a node, trimmed, without the blank ones.
export const entryLines = (node: NodeDraft): string[] =>
	node.entries
		.split('\n')
		.map((line) => line.trim())
		.filter(Boolean);

// The nodes renamed, from the name they are saved by to the one they have now: the entries that
// name a node by the name it had name it by the new one, unless another node took the old one.
export function renamedNodes(draft: NodesDraft): Record<string, string> {
	const names = new Set(draft.nodes.map((node) => node.name.trim()));
	const renamed: Record<string, string> = {};
	for (const node of draft.nodes) {
		const name = node.name.trim();
		if (node.saved && node.saved !== name && !names.has(node.saved)) renamed[node.saved] = name;
	}
	return renamed;
}

// The entries of a node as they are written: renamed nodes by their new name, each once.
function nodeEntries(node: NodeDraft, renamed: Record<string, string>): string[] {
	const entries: string[] = [];
	for (const line of entryLines(node)) {
		const entry = isURLEntry(line) ? line : (renamed[line] ?? line);
		if (!entries.includes(entry)) entries.push(entry);
	}
	return entries;
}

// The draft as it would be written, the errors aside.
export function nodesChange(draft: NodesDraft): NodesChange {
	const renamed = renamedNodes(draft);
	const nodes = draft.nodes.map((node) => ({
		name: node.name.trim(),
		entries: nodeEntries(node, renamed)
	}));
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

// The draft as the server takes it, or the errors of the nodes that do not read. sshNodes are the
// names of the hosts of the SSH config, which an entry can name too.
export function readNodes(draft: NodesDraft, sshNodes: readonly string[] = []): NodesRead {
	const errors: NodesErrors = {};
	const mark = (node: NodeDraft, field: keyof NodeErrors, key: MessageKey) =>
		((errors[node.id] ??= {})[field] ??= key);
	const renamed = renamedNodes(draft);
	const known = new Set([...sshNodes, ...draft.nodes.map((node) => node.name.trim())]);
	const names = new Set<string>();
	for (const node of draft.nodes) {
		const name = node.name.trim();
		if (!name) mark(node, 'name', 'nodes.nameEmpty');
		else if (NODE_NAME_FORBIDDEN.test(name)) mark(node, 'name', 'nodes.nameInvalid');
		else if (names.has(name)) mark(node, 'name', 'nodes.nameTaken');
		names.add(name);
		const entries = nodeEntries(node, renamed);
		if (!entries.length) mark(node, 'entries', 'nodes.entriesEmpty');
		for (const entry of entries) {
			if (isURLEntry(entry)) {
				if (!SCHEME.test(entry)) mark(node, 'entries', 'nodes.entryNoScheme');
			} else if (entry === name) mark(node, 'entries', 'nodes.entrySelf');
			else if (!known.has(entry)) mark(node, 'entries', 'nodes.entryUnknown');
		}
	}
	return Object.keys(errors).length
		? { ok: false, errors }
		: { ok: true, change: nodesChange(draft) };
}

// Once saved, the nodes are saved by the names they have now, and their entries name the renamed
// ones by their new names.
export function markNodesSaved(draft: NodesDraft) {
	const renamed = renamedNodes(draft);
	for (const node of draft.nodes) {
		if (Object.keys(renamed).length) node.entries = nodeEntries(node, renamed).join('\n');
		node.saved = node.name.trim();
	}
}

// Takes a node out of the draft, and its name out of the entries of the others.
export function removeNode(draft: NodesDraft, index: number): NodeDraft {
	const [node] = draft.nodes.splice(index, 1);
	const names = new Set([node.saved, node.name.trim()].filter(Boolean));
	for (const other of draft.nodes) {
		const lines = other.entries.split('\n');
		const kept = lines.filter((line) => !names.has(line.trim()));
		if (kept.length !== lines.length) other.entries = kept.join('\n');
	}
	return node;
}
