import type { Action } from 'svelte/action';

export interface ShortcutOptions {
	key: string;
	handler: (event: KeyboardEvent) => void;
}

// Every dialog of the app is modal: one open that `node` is not in covers it.
const coveredByDialog = (node: HTMLElement) =>
	Array.from(document.querySelectorAll('dialog[open]')).some((dialog) => !dialog.contains(node));

// Ctrl/Cmd+key on the page runs `handler`; not while a dialog covers `node`, where the key does
// nothing (the browser's own action stays off).
export const shortcut: Action<HTMLElement, ShortcutOptions> = (node, options) => {
	let current = options;
	const onKeydown = (event: KeyboardEvent) => {
		if (!(event.ctrlKey || event.metaKey)) return;
		if (event.key.toLowerCase() !== current.key.toLowerCase() || !node.isConnected) return;
		event.preventDefault();
		if (!coveredByDialog(node)) current.handler(event);
	};
	document.addEventListener('keydown', onKeydown);
	return {
		update(next) {
			current = next;
		},
		destroy() {
			document.removeEventListener('keydown', onKeydown);
		}
	};
};
