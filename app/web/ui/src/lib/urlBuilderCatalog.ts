import rawLayers from './data/proxy_layers.json';
import rawLayouts from './data/proxy_layouts.json';
import type { MessageKey } from './i18n.svelte';

// What the URL builder knows of each proxy: the layout of its fields and the planes of the layers it may be carried
// over. urlBuilder.ts reads and writes URLs with it.

type LayoutInputKind = 'span' | 'text' | 'password' | 'select' | 'file';
export type BuilderField =
	| 'username'
	| 'password'
	| 'host'
	| 'port'
	| 'encrypto'
	| 'command'
	| 'path'
	| StackField
	| `opt.${string}`;

// What a proxy is carried over: its layers, outermost first and joined with '+', and its network ('' lets
// permuteproxy pick TCP or UDP). The options of the proxy and its layers are the fields opt.<key>; extra keeps the
// query parameters the builder does not know, verbatim.
export type StackField = 'layers' | 'network' | 'extra';

export interface LayoutInput {
	name?: BuilderField;
	kind: LayoutInputKind;
	label?: MessageKey;
	value?: string;
	option?: boolean;
	items?: string[];
	placeholder?: string;
}

export interface ProxyLayout {
	name: string;
	inputs: LayoutInput[];
	// The permuteproxy scheme of a proxy that may be carried over layers; absent for command clients.
	scheme?: string;
}

export type BuilderValues = Partial<Record<BuilderField, string | undefined>>;

export const layouts = rawLayouts as ProxyLayout[];

// The planes of permuteproxy: a stream of bytes, or datagrams.
export type Plane = 'stream' | 'packet';

// An option of a client, its query parameter. A placeholder of {host} shows the host.
export interface LayerOption {
	key: string;
	kind: 'text' | 'file' | 'secret' | 'bool' | 'select';
	items?: string[];
	placeholder?: string;
}

export interface Planes {
	requires?: Plane[];
	provides?: Plane[];
	preserves?: Plane[];
	options?: LayerOption[];
}

interface Adapter extends Planes {
	name: string;
}

interface NetworkSpec {
	name: string;
	plane: Plane;
	address: 'host' | 'path';
}

// The planes each layer needs beneath it and offers above, as permuteproxy declares them; a Go test checks
// this catalog against permuteproxy through proxy_chains.golden.json.
export const catalog = rawLayers as {
	proxies: Record<string, Planes>;
	adapters: Adapter[];
	networks: NetworkSpec[];
};

const ALIASES: Record<string, string> = { ss: 'shadowsocks', cmd: 'command', nc: 'netcat' };

export function layoutFor(protocol: string): ProxyLayout | undefined {
	const name = protocol.toLowerCase();
	return layouts.find((layout) => layout.name === (ALIASES[name] ?? name));
}

export const layoutForScheme = (scheme: string) =>
	layouts.find((layout) => layout.scheme === scheme.toLowerCase());

// The scheme as it is written in a URL, and the layout's name where it says more (ss, cmd:, nc:).
export function protocolLabel(layout: ProxyLayout): string {
	const scheme =
		layout.scheme ?? layout.inputs.find((input) => input.kind === 'span')?.value ?? layout.name;
	const short = scheme.replace(/:$/, '');
	return short === layout.name ? scheme : `${scheme} (${layout.name})`;
}

export const fieldsOf = (layout: ProxyLayout): (LayoutInput & { name: BuilderField })[] =>
	layout.inputs.filter(
		(input): input is LayoutInput & { name: BuilderField } => input.kind !== 'span'
	);

export const stackOf = (values: BuilderValues): string[] =>
	values.layers ? values.layers.split('+') : [];

const networkOf = (values: BuilderValues) =>
	catalog.networks.find((network) => network.name === values.network);

export const adapterOf = (name: string) =>
	catalog.adapters.find((adapter) => adapter.name === name);

// The address takes a socket path in place of host and port over a unix network.
export const pathAddress = (values: BuilderValues): boolean =>
	networkOf(values)?.address === 'path';

export const optionField = (key: string): BuilderField => `opt.${key}`;

// The options of the proxy and of each layer, outermost first. A URL sets each option once, and permuteproxy gives it
// to the outermost layer that takes it, so a layer lists only the options no layer above it takes; shared names the
// layer above that sets the others.
export interface StackOptions {
	// -1 for the proxy, else the index of the layer.
	index: number;
	name: string;
	options: LayerOption[];
	shared: string | null;
}

export const entriesOf = (layout: ProxyLayout, values: BuilderValues): [string, Planes][] => [
	[layout.scheme ?? '', catalog.proxies[layout.scheme ?? ''] ?? {}],
	...stackOf(values).map((name): [string, Planes] => [name, adapterOf(name) ?? {}])
];

export function stackOptions(layout: ProxyLayout, values: BuilderValues): StackOptions[] {
	if (!layout.scheme) return [];
	const owners = new Map<string, string>();
	return entriesOf(layout, values).map(([name, spec], position) => {
		const all = spec.options ?? [];
		const options = all.filter((option) => !owners.has(option.key));
		const shared = all.find((option) => owners.has(option.key));
		const label = position ? `${position}` : name;
		for (const option of options) owners.set(option.key, label);
		return { index: position - 1, name, options, shared: shared ? owners.get(shared.key)! : null };
	});
}

// The fields of the address and credentials: host and port, or the socket path over a unix network.
export function addressFieldsOf(
	layout: ProxyLayout,
	values: BuilderValues
): (LayoutInput & { name: BuilderField })[] {
	const fields = fieldsOf(layout);
	if (!layout.scheme || !pathAddress(values)) return fields;
	const at = fields.findIndex((field) => field.name === 'host');
	const path: LayoutInput & { name: BuilderField } = {
		name: 'path',
		kind: 'text',
		placeholder: '/run/proxy.sock'
	};
	return [
		...fields.slice(0, at),
		path,
		...fields.filter((field, index) => index > at && field.name !== 'port')
	];
}

export interface StackError {
	layer: string;
	plane: Plane;
}

const mask = (planes: Plane[] = []) =>
	planes.reduce((bits, plane) => bits | (plane === 'stream' ? 1 : 2), 0);

// Checks the stack as permuteproxy does, from the network up: each layer needs the planes it requires from the one
// beneath it, and offers what it provides and what it preserves of those. The innermost misfit is reported.
export function checkStack(proxy: string, layers: string[], network: string): StackError | null {
	const specs: [string, Planes][] = [[proxy, catalog.proxies[proxy] ?? {}]];
	for (const name of layers) specs.push([name, adapterOf(name) ?? {}]);
	const inner = specs[specs.length - 1][1];
	const carrier = catalog.networks.find((entry) => entry.name === network);
	let avail = carrier ? mask([carrier.plane]) : mask(inner.requires) | mask(inner.preserves);
	for (let index = specs.length - 1; index >= 0; index--) {
		const [layer, spec] = specs[index];
		const requires = mask(spec.requires);
		if ((avail & requires) !== requires) {
			return { layer, plane: requires & ~avail & 1 ? 'stream' : 'packet' };
		}
		avail = mask(spec.provides) | (avail & mask(spec.preserves));
		if (!avail) return { layer, plane: 'stream' };
	}
	return null;
}

// The layer to add beneath the stack: the first one that keeps it fitting, or TLS, the first, when none does.
export function fittingLayer(layout: ProxyLayout, values: BuilderValues): string {
	const proxy = layout.scheme ?? '';
	const current = stackOf(values);
	const fitting = catalog.adapters.find(
		(adapter) => !checkStack(proxy, [...current, adapter.name], values.network ?? '')
	);
	return (fitting ?? catalog.adapters[0]).name;
}
