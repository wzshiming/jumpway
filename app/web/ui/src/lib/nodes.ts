import { list } from './list';
import type { Nodes, Nullable, ProxyNode } from './types';

// The nodes a hop can name among its URLs, those of the config first, then those of the SSH config
// that none of the config takes the name of, as the server finds them.

// A node is known by a name a URL cannot have: no whitespace, ":", "/" or "|". An entry of a hop
// with a ":" is a URL; one without names a node.
export const NODE_NAME_FORBIDDEN = /[\s:/|]/;

export const isNodeName = (value: string): boolean =>
	value !== '' && !NODE_NAME_FORBIDDEN.test(value);

// Where a node a hop can name comes from.
export type NodeOrigin = 'config' | 'ssh';

export interface KnownNode extends ProxyNode {
	origin: NodeOrigin;
}

// The nodes a hop can name, by name.
export function knownNodes(nodes: Nullable<Nodes>): Map<string, KnownNode> {
	const known = new Map<string, KnownNode>();
	for (const node of list(nodes?.nodes)) known.set(node.name, { ...node, origin: 'config' });
	for (const node of list(nodes?.ssh_nodes))
		if (!known.has(node.name)) known.set(node.name, { ...node, origin: 'ssh' });
	return known;
}

export const isGroup = (node: ProxyNode): boolean => !node.url;

// The URLs a node stands for: its own, or those of the nodes of its group, each once.
export function nodeURLs(name: string, known: ReadonlyMap<string, ProxyNode>): string[] {
	const urls: string[] = [];
	const visit = (current: string, path: readonly string[]) => {
		const node = known.get(current);
		if (!node || path.includes(current)) return;
		if (node.url) {
			if (!urls.includes(node.url)) urls.push(node.url);
			return;
		}
		for (const member of list(node.nodes)) visit(member, [...path, current]);
	};
	visit(name, []);
	return urls;
}
