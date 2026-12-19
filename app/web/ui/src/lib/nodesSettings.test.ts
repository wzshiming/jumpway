import { describe, expect, test } from 'vitest';
import { isNodeName, knownNodes, nodeURLs } from './nodes';
import {
	draftMember,
	markNodesSaved,
	newNodeDraft,
	nodesDraftFrom,
	nodesSnapshot,
	readNodes,
	removeNode,
	sshMember
} from './nodesSettings';
import type { Nodes } from './types';

const stored: Nodes = {
	nodes: [
		{ name: 'hk', url: 'socks5://hk.example:1080' },
		{ name: 'jp', url: 'socks5://jp.example:1080' },
		{ name: 'overseas', nodes: ['hk', 'jp', 'lab'] }
	],
	ssh_config: { enabled: true },
	ssh_nodes: [{ name: 'lab', url: 'ssh://lab.example:22' }],
	users: { overseas: ['office'] }
};

describe('nodes', () => {
	test('a name is what a URL cannot be', () => {
		for (const name of ['hk', 'HK-01', '香港', 'edge.example']) expect(isNodeName(name)).toBe(true);
		for (const value of ['', 'a b', 'socks5://h:1', 'h:1', 'a/b', 'a|b']) {
			expect(isNodeName(value)).toBe(false);
		}
	});

	test('the nodes of the config come before those of the SSH config, and a group stands for the URLs of its nodes', () => {
		const known = knownNodes({
			...stored,
			ssh_nodes: [...(stored.ssh_nodes ?? []), { name: 'hk', url: 'ssh://other:22' }]
		});
		expect([...known.keys()]).toEqual(['hk', 'jp', 'overseas', 'lab']);
		expect(known.get('hk')?.origin).toBe('config');
		expect(known.get('lab')?.origin).toBe('ssh');
		expect(nodeURLs('overseas', known)).toEqual([
			'socks5://hk.example:1080',
			'socks5://jp.example:1080',
			'ssh://lab.example:22'
		]);
		expect(nodeURLs('nowhere', known)).toEqual([]);
		// A group that comes back to itself stops there.
		const loop = knownNodes({
			...stored,
			nodes: [
				{ name: 'a', nodes: ['b'] },
				{ name: 'b', nodes: ['a'] }
			]
		});
		expect(nodeURLs('a', loop)).toEqual([]);
	});
});

describe('nodesSettings', () => {
	test('a draft reads back as it was stored, its groups by their members', () => {
		const draft = nodesDraftFrom(stored);
		const [hk, jp, group] = draft.nodes;
		expect(group.kind).toBe('group');
		expect(group.members).toEqual([draftMember(hk), draftMember(jp), sshMember('lab')]);
		const read = readNodes(draft);
		expect(read).toEqual({
			ok: true,
			change: { nodes: stored.nodes, ssh_config: { enabled: true } }
		});
	});

	test('a renamed node is written with the name it had, and the groups name it by the new one', () => {
		const draft = nodesDraftFrom(stored);
		const before = nodesSnapshot(draft);
		draft.nodes[0].name = 'hongkong';
		draft.sshFile = ' ~/.ssh/work ';
		expect(nodesSnapshot(draft)).not.toBe(before);
		const read = readNodes(draft);
		if (!read.ok) throw new Error('did not read');
		expect(read.change.renamed).toEqual({ hk: 'hongkong' });
		expect(read.change.nodes[2]).toEqual({ name: 'overseas', nodes: ['hongkong', 'jp', 'lab'] });
		expect(read.change.ssh_config).toEqual({ enabled: true, file: '~/.ssh/work' });
		markNodesSaved(draft);
		const again = readNodes(draft);
		expect(again.ok && again.change.renamed).toBeUndefined();
	});

	test('a node taken out leaves the groups that held it', () => {
		const draft = nodesDraftFrom(stored);
		removeNode(draft, 0);
		expect(draft.nodes[1].members).toEqual([draftMember(draft.nodes[0]), sshMember('lab')]);
	});

	test('what does not read is marked on the node', () => {
		const draft = nodesDraftFrom({ ...stored, nodes: [], ssh_nodes: [] });
		const blank = newNodeDraft();
		const spaced = { ...newNodeDraft(), name: 'a b', url: 'host:1080' };
		const first = { ...newNodeDraft(), name: 'x', url: 'socks5://x:1' };
		const twin = { ...newNodeDraft(), name: 'x', url: 'nope' };
		const group = { ...newNodeDraft('group'), name: 'g' };
		draft.nodes.push(blank, spaced, first, twin, group);
		expect(readNodes(draft)).toEqual({
			ok: false,
			errors: {
				[blank.id]: { name: 'nodes.nameEmpty', url: 'hopUrlEmpty' },
				[spaced.id]: { name: 'nodes.nameInvalid' },
				[twin.id]: { name: 'nodes.nameTaken', url: 'nodes.urlNoScheme' },
				[group.id]: { members: 'nodes.membersEmpty' }
			}
		});
	});
});
