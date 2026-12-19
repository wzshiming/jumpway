import { describe, expect, test } from 'vitest';
import { isNodeName, knownNodes, nodeURLs } from './nodes';
import {
	draftNodes,
	markNodesSaved,
	newNodeDraft,
	nodesDraftFrom,
	nodesSnapshot,
	readNodes,
	removeNode
} from './nodesSettings';
import type { Nodes } from './types';
import { newUrl } from './wayDraft';

const stored: Nodes = {
	nodes: [
		{ name: 'hk', entries: ['socks5://hk.example:1080'] },
		{ name: 'jp', entries: ['socks5://jp.example:1080'] },
		{ name: 'overseas', entries: ['hk', 'jp', 'lab', 'socks5://sg.example:1080'] }
	],
	ssh_config: { enabled: true },
	ssh_nodes: [{ name: 'lab', entries: ['ssh://lab.example:22'] }],
	users: { overseas: ['office'] }
};

describe('nodes', () => {
	test('a name is what a URL cannot be', () => {
		for (const name of ['hk', 'HK-01', '香港', 'edge.example']) expect(isNodeName(name)).toBe(true);
		for (const value of ['', 'a b', 'socks5://h:1', 'h:1', 'a/b', 'a|b']) {
			expect(isNodeName(value)).toBe(false);
		}
	});

	test('the nodes of the config come before those of the SSH config, and a node stands for the URLs of the nodes it names', () => {
		const known = knownNodes({
			...stored,
			ssh_nodes: [...(stored.ssh_nodes ?? []), { name: 'hk', entries: ['ssh://other:22'] }]
		});
		expect([...known.keys()]).toEqual(['hk', 'jp', 'overseas', 'lab']);
		expect(known.get('hk')?.origin).toBe('config');
		expect(known.get('lab')?.origin).toBe('ssh');
		expect(nodeURLs('overseas', known)).toEqual([
			'socks5://hk.example:1080',
			'socks5://jp.example:1080',
			'ssh://lab.example:22',
			'socks5://sg.example:1080'
		]);
		expect(nodeURLs('nowhere', known)).toEqual([]);
		// A node that comes back to itself stops there.
		const loop = knownNodes({
			...stored,
			nodes: [
				{ name: 'a', entries: ['b'] },
				{ name: 'b', entries: ['a', 'socks5://b:1'] }
			]
		});
		expect(nodeURLs('a', loop)).toEqual(['socks5://b:1']);
	});
});

const values = (node: { entries: { value: string }[] }) => node.entries.map((url) => url.value);

describe('nodesSettings', () => {
	test('a draft reads back as it was stored, its entries as rows', () => {
		const draft = nodesDraftFrom(stored);
		expect(values(draft.nodes[2])).toEqual(['hk', 'jp', 'lab', 'socks5://sg.example:1080']);
		// Blank rows, spaces and entries twice are left out.
		draft.nodes[0].entries = [' socks5://hk.example:1080 ', '', 'socks5://hk.example:1080'].map(
			newUrl
		);
		expect(readNodes(draft, ['lab'])).toEqual({
			ok: true,
			change: { nodes: stored.nodes, ssh_config: { enabled: true } }
		});
	});

	test('a renamed node is written with the name it had, and the other nodes name it by the new one', () => {
		const draft = nodesDraftFrom(stored);
		const before = nodesSnapshot(draft);
		draft.nodes[0].name = 'hongkong';
		draft.sshFile = ' ~/.ssh/work ';
		expect(nodesSnapshot(draft)).not.toBe(before);
		// Until saved, the old name still tells what it stands for, and is not offered.
		const known = draftNodes(draft, stored.ssh_nodes ?? []);
		expect(nodeURLs('hk', known)).toEqual(['socks5://hk.example:1080']);
		const read = readNodes(draft, ['lab']);
		if (!read.ok) throw new Error('did not read');
		expect(read.change.renamed).toEqual({ hk: 'hongkong' });
		expect(read.change.nodes[2].entries).toEqual([
			'hongkong',
			'jp',
			'lab',
			'socks5://sg.example:1080'
		]);
		expect(read.change.ssh_config).toEqual({ enabled: true, file: '~/.ssh/work' });
		const saved = nodesSnapshot(draft);
		markNodesSaved(draft);
		expect(values(draft.nodes[2])[0]).toBe('hongkong');
		expect(nodesSnapshot(draft)).toBe(saved);
		const again = readNodes(draft, ['lab']);
		expect(again.ok && again.change.renamed).toBeUndefined();
	});

	test('a node taken out leaves the entries of the others', () => {
		const draft = nodesDraftFrom(stored);
		removeNode(draft, 0);
		expect(values(draft.nodes[1])).toEqual(['jp', 'lab', 'socks5://sg.example:1080']);
	});

	test('what does not read is marked on the node and on its rows, as on a hop', () => {
		const draft = nodesDraftFrom({ ...stored, nodes: [], ssh_nodes: [] });
		const blank = newNodeDraft();
		const spaced = { ...newNodeDraft(['socks5://a:1']), name: 'a b' };
		const first = { ...newNodeDraft(['socks5://x:1']), name: 'x' };
		const twin = { ...newNodeDraft(['host']), name: 'x' };
		const unknown = { ...newNodeDraft(['x', 'nowhere', '1host:1080']), name: 'g' };
		const self = { ...newNodeDraft(['s']), name: 's' };
		draft.nodes.push(blank, spaced, first, twin, unknown, self);
		const [nowhere, noScheme] = unknown.entries.slice(1);
		expect(readNodes(draft)).toEqual({
			ok: false,
			errors: {
				[blank.id]: { name: 'nodes.nameEmpty', urls: { [blank.entries[0].id]: 'hopUrlEmpty' } },
				[spaced.id]: { name: 'nodes.nameInvalid' },
				[twin.id]: { name: 'nodes.nameTaken', urls: { [twin.entries[0].id]: 'nodes.hopUnknown' } },
				[unknown.id]: {
					urls: { [nowhere.id]: 'nodes.hopUnknown', [noScheme.id]: 'hopUrlNoScheme' }
				},
				[self.id]: { urls: { [self.entries[0].id]: 'nodes.entrySelf' } }
			}
		});
	});
});
