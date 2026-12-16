import { SvelteSet } from 'svelte/reactivity';

export interface ExpandedRows<K> {
	has(key: K): boolean;
	toggle(key: K): void;
	// Opens a row; an open row stays open.
	open(key: K): void;
}

// Which rows of a list are open, by key. Keys outlive the rows, so a row that disappears on one
// poll and returns on the next opens as it was.
export function expandedRows<K>(): ExpandedRows<K> {
	const keys = new SvelteSet<K>();
	return {
		has: (key) => keys.has(key),
		toggle: (key) => {
			if (keys.has(key)) keys.delete(key);
			else keys.add(key);
		},
		open: (key) => {
			keys.add(key);
		}
	};
}
