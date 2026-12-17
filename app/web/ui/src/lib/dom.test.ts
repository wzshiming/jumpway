import { afterEach, describe, expect, test, vi } from 'vitest';
import { placeBelow, placeBeside, showInTopLayer } from './dom';

// A viewport of 1024 × 768 and an anchor and a box of the given sizes.
function layout(anchor: Partial<DOMRect>, box: { width: number; height: number }) {
	for (const [key, value] of [
		['clientWidth', 1024],
		['clientHeight', 768]
	] as const)
		Object.defineProperty(document.documentElement, key, { configurable: true, value });
	const owner = document.createElement('button');
	vi.spyOn(owner, 'getBoundingClientRect').mockReturnValue(anchor as DOMRect);
	const floating = document.createElement('div');
	Object.defineProperty(floating, 'offsetWidth', { value: box.width });
	Object.defineProperty(floating, 'offsetHeight', { value: box.height });
	return { owner, floating };
}

afterEach(() => {
	delete (document.documentElement as { clientWidth?: unknown }).clientWidth;
	delete (document.documentElement as { clientHeight?: unknown }).clientHeight;
	vi.restoreAllMocks();
});

describe('placeBelow', () => {
	const anchor = { left: 100, top: 200, bottom: 220, width: 40, right: 140 };

	test('goes below the anchor, lined up with its left edge or centred on it', () => {
		const { owner, floating } = layout(anchor, { width: 100, height: 50 });
		expect(placeBelow(owner, floating, 'start')).toEqual({ left: 100, top: 226 });
		expect(placeBelow(owner, floating, 'center')).toEqual({ left: 70, top: 226 });
	});

	test('stays inside the viewport at the sides', () => {
		const right = layout({ ...anchor, left: 1000, right: 1040 }, { width: 100, height: 50 });
		expect(placeBelow(right.owner, right.floating, 'start').left).toBe(916);
		const left = layout({ ...anchor, left: 0, right: 40 }, { width: 100, height: 50 });
		expect(placeBelow(left.owner, left.floating, 'center').left).toBe(8);
	});

	test('goes above when it fits there and not below, and stays below when it fits neither', () => {
		const low = layout({ ...anchor, top: 700, bottom: 720 }, { width: 100, height: 50 });
		expect(placeBelow(low.owner, low.floating, 'start').top).toBe(644);
		const tall = layout({ ...anchor, top: 300, bottom: 320 }, { width: 100, height: 600 });
		expect(placeBelow(tall.owner, tall.floating, 'start').top).toBe(326);
	});
});

test('placeBeside goes to the right of the anchor, level with its top, inside the viewport', () => {
	const { owner, floating } = layout(
		{ left: 10, right: 50, top: 700, bottom: 740 },
		{ width: 200, height: 120 }
	);
	expect(placeBeside(owner, floating)).toEqual({ left: 58, top: 640 });
});

describe('showInTopLayer', () => {
	afterEach(() => {
		delete (HTMLElement.prototype as { showPopover?: unknown }).showPopover;
	});

	const stub = (showPopover: () => void) =>
		Object.defineProperty(HTMLElement.prototype, 'showPopover', {
			configurable: true,
			value: showPopover
		});

	test('shows the popover, and says so', () => {
		const showPopover = vi.fn();
		stub(showPopover);
		const element = document.createElement('div');
		expect(showInTopLayer(element)).toBe(true);
		expect(showPopover.mock.instances[0]).toBe(element);
	});

	test('reports a busy top layer, and lets any other error through', () => {
		stub(() => {
			throw new DOMException('busy', 'InvalidStateError');
		});
		expect(showInTopLayer(document.createElement('div'))).toBe(false);
		stub(() => {
			throw new DOMException('no popover attribute', 'NotSupportedError');
		});
		expect(() => showInTopLayer(document.createElement('div'))).toThrow('no popover attribute');
	});
});
