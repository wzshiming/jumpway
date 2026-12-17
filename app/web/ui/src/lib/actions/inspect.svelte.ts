import type { Action } from 'svelte/action';
import type { PathHop } from '../types';
import { hideTooltip } from './tooltip.svelte';

// What a detail card can describe: an address (IP or domain name, with or without a port), a rule
// by name, a local process, a proxy hop of a chain, the path of a connection or a virtual channel.
export type Subject =
	| { kind: 'address'; value: string }
	| { kind: 'rule'; name: string }
	| { kind: 'process'; pid: number; name: string }
	| { kind: 'proxy'; title: string; urls: readonly string[] }
	| { kind: 'path'; path: readonly PathHop[]; target: string }
	| { kind: 'channel'; name: string };

export const INSPECT_ID = 'inspect';
// A hover waits this long before opening a card, so moving across a list does not flash cards.
const INSPECT_HOVER_DELAY_MS = 250;
// And this long before closing it, so the pointer can move from the trigger into the card.
const INSPECT_LEAVE_DELAY_MS = 200;

let subject = $state.raw<Subject | null>(null);
let anchor = $state.raw<HTMLElement | null>(null);
let pinned = $state(false);
let openTimer: ReturnType<typeof setTimeout> | undefined;
// The trigger whose hover openTimer waits to open; only its own leave or removal cancels it.
let opening: HTMLElement | null = null;
let closeTimer: ReturnType<typeof setTimeout> | undefined;
// The trigger focus is being given back to: its focusin must not open the card again.
let returning: HTMLElement | null = null;

// The single InspectHost renders the card of `subject` anchored to `anchor` under id INSPECT_ID.
export const inspector = {
	get subject() {
		return subject;
	},
	get anchor() {
		return anchor;
	},
	get pinned() {
		return pinned;
	},
	// The pointer is over the card: keep it open.
	hold() {
		clearTimeout(closeTimer);
	},
	// The pointer left the card: close it soon unless it is pinned.
	release() {
		if (!pinned) scheduleClose();
	}
};

function mark(node: HTMLElement | null, open: boolean) {
	node?.setAttribute('aria-expanded', String(open));
}

// Cancels the pending hover open: any trigger's, or only `of`'s when given.
function cancelOpen(of?: HTMLElement) {
	if (of && opening !== of) return;
	clearTimeout(openTimer);
	opening = null;
}

function openInspector(node: HTMLElement, next: Subject, pin: boolean) {
	cancelOpen();
	clearTimeout(closeTimer);
	if (anchor !== node) mark(anchor, false);
	hideTooltip();
	anchor = node;
	subject = next;
	pinned = pin;
	mark(node, true);
}

export function closeInspector() {
	cancelOpen();
	clearTimeout(closeTimer);
	mark(anchor, false);
	anchor = null;
	subject = null;
	pinned = false;
}

// Closes the card. When focus was inside it, focus goes back to the trigger, which does not open
// the card again.
export function dismissInspector(card: HTMLElement | null) {
	const back = card?.contains(document.activeElement) ? anchor : null;
	closeInspector();
	if (!back) return;
	returning = back;
	try {
		back.focus();
	} finally {
		returning = null;
	}
}

function scheduleClose() {
	clearTimeout(closeTimer);
	closeTimer = setTimeout(closeInspector, INSPECT_LEAVE_DELAY_MS);
}

const sameSubject = (a: Subject, b: Subject) => JSON.stringify(a) === JSON.stringify(b);

// Hover or focus shows the card of `value`; a click pins it, and gives it focus, until Escape, a
// click elsewhere, another click on the trigger or focus leaving it.
export const inspect: Action<HTMLElement, Subject | null | undefined> = (node, value) => {
	let current = value ?? null;
	node.setAttribute('aria-haspopup', 'dialog');
	node.setAttribute('aria-controls', INSPECT_ID);
	mark(node, false);
	const enter = (event: Event) => {
		if (!current || returning === node || (anchor === node && pinned)) return;
		clearTimeout(closeTimer);
		if (anchor === node) return;
		const target = current;
		cancelOpen();
		if (event.type === 'focusin') {
			openInspector(node, target, false);
			return;
		}
		opening = node;
		openTimer = setTimeout(() => {
			opening = null;
			if (node.isConnected) openInspector(node, target, false);
		}, INSPECT_HOVER_DELAY_MS);
	};
	const leave = () => {
		cancelOpen(node);
		if (anchor === node && !pinned) scheduleClose();
	};
	const click = (event: MouseEvent) => {
		if (!current) return;
		// Links still navigate; the card only opens from a plain trigger.
		if (node instanceof HTMLAnchorElement) return;
		event.preventDefault();
		event.stopPropagation();
		if (anchor === node && pinned) closeInspector();
		else openInspector(node, current, true);
	};
	node.addEventListener('pointerenter', enter);
	node.addEventListener('focusin', enter);
	node.addEventListener('pointerleave', leave);
	node.addEventListener('focusout', leave);
	node.addEventListener('click', click);
	return {
		update(next) {
			current = next ?? null;
			if (anchor === node) {
				if (!current) closeInspector();
				else if (subject && !sameSubject(subject, current)) subject = current;
			}
		},
		destroy() {
			cancelOpen(node);
			if (anchor === node) closeInspector();
			node.removeEventListener('pointerenter', enter);
			node.removeEventListener('focusin', enter);
			node.removeEventListener('pointerleave', leave);
			node.removeEventListener('focusout', leave);
			node.removeEventListener('click', click);
		}
	};
};
