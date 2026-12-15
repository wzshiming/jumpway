// Opens a <details> when it first renders with `open` true, and leaves it to the user afterwards: a bound
// `open` would fold the section away while it is being edited, the moment its condition turns false.
export function openInitially(node: HTMLDetailsElement, open: boolean) {
	if (open) node.open = true;
}
