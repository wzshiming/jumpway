import { configsApi } from './api';
import { knownNodes, type KnownNode } from './nodes';
import type { Nodes } from './types';

// The nodes the hops can name, for the pages that show or edit hops to tell what a name stands for.
// Read once a page needs them, and again when the rule editor opens and the nodes page saves.

let known = $state.raw<ReadonlyMap<string, KnownNode>>(new Map());
let asked = false;

export const nodeIndex = {
	get known(): ReadonlyMap<string, KnownNode> {
		return known;
	},
	set(nodes: Nodes) {
		asked = true;
		known = knownNodes(nodes);
	},
	// Reads them now; a failed read leaves them as they were, to be asked for again.
	refresh(signal?: AbortSignal) {
		asked = true;
		configsApi.getNodes(signal).then(
			(nodes) => (known = knownNodes(nodes)),
			() => (asked = false)
		);
	},
	// Reads them unless they were.
	ensure() {
		if (!asked) this.refresh();
	}
};
