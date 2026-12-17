// A DOM id derived from an arbitrary key; "_hex_" escapes keep it selector-safe and injective.
export const elementId = (prefix: string, key: string): string =>
	prefix +
	'-' +
	key.replace(/[^A-Za-z0-9-]/gu, (char) => '_' + char.codePointAt(0)!.toString(16) + '_');

// Floating boxes (tooltip, detail card, menu) keep this far inside the viewport.
const MARGIN = 8;
// And this far from the element they belong to, above or below it.
const GAP = 6;

export interface Placement {
	left: number;
	top: number;
}

const viewport = () => document.documentElement;

// The start of a box of `size` at `start`, moved back inside a viewport `room` long.
const clamp = (start: number, size: number, room: number) =>
	Math.max(MARGIN, Math.min(start, room - size - MARGIN));

// Below `anchor`, or above it when it fits there and not below. `align` lines the box up with the
// anchor's left edge or its centre.
export function placeBelow(
	anchor: HTMLElement,
	box: HTMLElement,
	align: 'start' | 'center'
): Placement {
	const rect = anchor.getBoundingClientRect();
	const { offsetWidth: width, offsetHeight: height } = box;
	const { clientWidth, clientHeight } = viewport();
	const start = align === 'center' ? rect.left + rect.width / 2 - width / 2 : rect.left;
	const below = rect.bottom + GAP;
	const above = rect.top - GAP - height;
	const flip = below + height > clientHeight - MARGIN && above >= MARGIN;
	return { left: clamp(start, width, clientWidth), top: Math.max(MARGIN, flip ? above : below) };
}

// To the right of `anchor`, level with its top.
export function placeBeside(anchor: HTMLElement, box: HTMLElement): Placement {
	const rect = anchor.getBoundingClientRect();
	const { clientWidth, clientHeight } = viewport();
	return {
		left: clamp(rect.right + MARGIN, box.offsetWidth, clientWidth),
		top: clamp(rect.top, box.offsetHeight, clientHeight)
	};
}

// Shows a popover in the top layer, above a modal drawer. False when the top layer is busy: focus
// can return while another popover is still changing its state, so try again in the next frame.
export function showInTopLayer(popover: HTMLElement): boolean {
	try {
		popover.showPopover?.();
		return true;
	} catch (error) {
		if (error instanceof DOMException && error.name === 'InvalidStateError') return false;
		throw error;
	}
}

const TAB_STOP =
	'a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]';

// The elements inside `root` that Tab stops at, in document order.
export const tabStops = (root: HTMLElement): HTMLElement[] =>
	Array.from(root.querySelectorAll<HTMLElement>(TAB_STOP)).filter(
		(element) => element.tabIndex >= 0 && !element.closest('[hidden], [inert]')
	);
