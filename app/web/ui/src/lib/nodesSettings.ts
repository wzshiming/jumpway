import type { MessageKey } from './i18n.svelte';
import { list } from './list';
import { isURLEntry, NODE_NAME_FORBIDDEN } from './nodes';
import type { Nodes, NodesChange, ProxyNode } from './types';
import { newUrl, readEntries, type UrlDraft } from './wayDraft';

// The nodes as the nodes page edits them: each a name and its entries, edited as the URLs of a hop
// are, each a proxy URL or the name of another node; and the SSH config more are loaded from.

export interface NodeDraft {
	id: number;
	// The name it is saved by, '' for a node not saved yet: a node whose name differs from it is
	// renamed, and the hops and nodes that name it follow.
	saved: string;
	name: string;
	// Its entries, as the rows of a hop.
	entries: UrlDraft[];
}

export interface NodesDraft {
	nodes: NodeDraft[];
	ssh: boolean;
	sshFile: string;
}

export interface NodeErrors {
	name?: MessageKey;
	// Of the entries, by UrlDraft.id.
	urls?: Record<number, MessageKey>;
}

// The errors of the nodes, by NodeDraft.id.
export type NodesErrors = Record<number, NodeErrors>;

let sequence = 0;

export const newNodeDraft = (entries: readonly string[] = ['']): NodeDraft => ({
	id: ++sequence,
	saved: '',
	name: '',
	entries: entries.map(newUrl)
});

export function nodesDraftFrom(stored: Nodes): NodesDraft {
	return {
		nodes: list(stored.nodes).map((node) => ({
			id: ++sequence,
			saved: node.name,
			name: node.name,
			entries: list(node.entries).map(newUrl)
		})),
		ssh: !!stored.ssh_config?.enabled,
		sshFile: stored.ssh_config?.file ?? ''
	};
}

// The entries of a node, trimmed, without the blank ones.
export const entryLines = (node: NodeDraft): string[] =>
	node.entries.map((url) => url.value.trim()).filter(Boolean);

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

export type NodesRead = { ok: true; change: NodesChange } | { ok: false; errors: NodesErrors };

// The draft as the server takes it, or the errors of the nodes that do not read. sshNodes are the
// names of the hosts of the SSH config, which an entry can name too.
export function readNodes(draft: NodesDraft, sshNodes: readonly string[] = []): NodesRead {
	const errors: NodesErrors = {};
	const renamed = renamedNodes(draft);
	const known = new Set([
		...sshNodes,
		...Object.keys(renamed),
		...draft.nodes.map((node) => node.name.trim())
	]);
	const names = new Set<string>();
	for (const node of draft.nodes) {
		const own: NodeErrors = {};
		const name = node.name.trim();
		if (!name) own.name = 'nodes.nameEmpty';
		else if (NODE_NAME_FORBIDDEN.test(name)) own.name = 'nodes.nameInvalid';
		else if (names.has(name)) own.name = 'nodes.nameTaken';
		names.add(name);
		readEntries(node.entries, (entry) => known.has(entry), own);
		for (const url of node.entries) {
			const entry = url.value.trim();
			if (entry && !isURLEntry(entry) && (renamed[entry] ?? entry) === name && !own.urls?.[url.id])
				(own.urls ??= {})[url.id] = 'nodes.entrySelf';
		}
		if (own.name || own.urls) errors[node.id] = own;
	}
	return Object.keys(errors).length
		? { ok: false, errors }
		: { ok: true, change: nodesChange(draft) };
}

// The nodes an entry can name, by name, as the draft has them now: those of the SSH config that
// none of the draft takes the name of after them, and the renamed by the names they are saved by.
export function draftNodes(
	draft: NodesDraft,
	sshNodes: readonly ProxyNode[]
): Map<string, ProxyNode> {
	const known = new Map<string, ProxyNode>();
	for (const node of draft.nodes) {
		const name = node.name.trim();
		if (name && !known.has(name)) known.set(name, { name, entries: entryLines(node) });
	}
	for (const node of sshNodes) if (!known.has(node.name)) known.set(node.name, node);
	// A row that still names a node by the name it is saved by names it by the new one once saved.
	for (const [from, to] of Object.entries(renamedNodes(draft)))
		if (!known.has(from)) known.set(from, { name: from, entries: [to] });
	return known;
}

// Once saved, the nodes are saved by the names they have now, and their entries name the renamed
// ones by their new names.
export function markNodesSaved(draft: NodesDraft) {
	const renamed = renamedNodes(draft);
	for (const node of draft.nodes) {
		for (const url of node.entries) {
			const entry = url.value.trim();
			if (!isURLEntry(entry) && renamed[entry]) url.value = renamed[entry];
		}
		node.saved = node.name.trim();
	}
}

// Takes a node out of the draft, and its name out of the entries of the others.
export function removeNode(draft: NodesDraft, index: number): NodeDraft {
	const [node] = draft.nodes.splice(index, 1);
	const names = new Set([node.saved, node.name.trim()].filter(Boolean));
	for (const other of draft.nodes) {
		const kept = other.entries.filter((url) => !names.has(url.value.trim()));
		if (kept.length !== other.entries.length) other.entries = kept.length ? kept : [newUrl()];
	}
	return node;
}
