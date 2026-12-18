// Loaded before every test file (vite.config.ts, test.setupFiles).

// jsdom has no Popover API (https://github.com/jsdom/jsdom/issues/3721) and never matches
// :popover-open, so its UA stylesheet hides every [popover] element, and from jsdom 30.1.3 an
// element hidden that way refuses focus. This stands in for the browser's: showPopover(),
// hidePopover() and togglePopover() keep the open state on an attribute, and a popover shows only
// while open, as in a browser. It fires no toggle events, :popover-open still never matches, and a
// popovertarget button does nothing.
const POPOVER_OPEN = 'data-test-popover-open';

function checkPopover(element: HTMLElement, action: string) {
	if (!element.hasAttribute('popover'))
		throw new DOMException(`${action}: not a popover`, 'NotSupportedError');
	if (!element.isConnected)
		throw new DOMException(`${action}: not in the document`, 'InvalidStateError');
}

if (typeof HTMLElement !== 'undefined' && !('showPopover' in HTMLElement.prototype)) {
	// Important: jsdom ranks this against the UA rule by specificity alone, which the UA rule wins.
	const style = document.createElement('style');
	style.textContent = `[popover][${POPOVER_OPEN}] { display: block !important; }`;
	document.head.append(style);
	const method = (value: (this: HTMLElement, force?: boolean) => unknown) => ({
		configurable: true,
		writable: true,
		value
	});
	Object.defineProperties(HTMLElement.prototype, {
		showPopover: method(function () {
			checkPopover(this, 'showPopover');
			this.setAttribute(POPOVER_OPEN, '');
		}),
		hidePopover: method(function () {
			checkPopover(this, 'hidePopover');
			this.removeAttribute(POPOVER_OPEN);
		}),
		togglePopover: method(function (force) {
			checkPopover(this, 'togglePopover');
			this.toggleAttribute(POPOVER_OPEN, force);
			return this.hasAttribute(POPOVER_OPEN);
		})
	});
}
