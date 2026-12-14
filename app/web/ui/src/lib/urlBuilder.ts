import rawLayers from './data/proxy_layers.json';
import rawLayouts from './data/proxy_layouts.json';
import type { MessageKey } from './i18n/en';

export type LayoutInputKind = 'span' | 'text' | 'password' | 'select' | 'file';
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

interface Planes {
	requires?: Plane[];
	provides?: Plane[];
	preserves?: Plane[];
	options?: LayerOption[];
}

export interface Adapter extends Planes {
	name: string;
}

export interface NetworkSpec {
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

const layoutForScheme = (scheme: string) =>
	layouts.find((layout) => layout.scheme === scheme.toLowerCase());

export const fieldsOf = (layout: ProxyLayout): (LayoutInput & { name: BuilderField })[] =>
	layout.inputs.filter(
		(input): input is LayoutInput & { name: BuilderField } => input.kind !== 'span'
	);

export const stackOf = (values: BuilderValues): string[] =>
	values.layers ? values.layers.split('+') : [];

const networkOf = (values: BuilderValues) =>
	catalog.networks.find((network) => network.name === values.network);

const adapterOf = (name: string) => catalog.adapters.find((adapter) => adapter.name === name);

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

const entriesOf = (layout: ProxyLayout, values: BuilderValues): [string, Planes][] => [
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

// The scheme of a layered proxy; HTTP straight over TLS is https, as permuteproxy writes it.
export function schemeOf(layout: ProxyLayout, values: BuilderValues): string {
	const tokens = [layout.scheme ?? layout.name, ...stackOf(values)];
	if (values.network) tokens.push(values.network);
	if (tokens[0] === 'http' && tokens[1] === 'tls') tokens.splice(0, 2, 'https');
	return tokens.join('+');
}

const layoutPort = (layout: ProxyLayout) =>
	layout.inputs.find((field) => field.name === 'port')?.value ?? '';

// HTTP straight over TLS takes the port of https, 443.
export function defaultPort(layout: ProxyLayout, values: BuilderValues): string {
	if (layout.scheme === 'http' && stackOf(values)[0] === 'tls') return '443';
	return layoutPort(layout);
}

const STACK_DEFAULTS: Record<StackField | 'path', string> = {
	layers: '',
	network: '',
	path: '',
	extra: ''
};

const isOption = (field: string) => field.startsWith('opt.');

export function initialValues(layout: ProxyLayout, values: BuilderValues = {}): BuilderValues {
	const initial: BuilderValues = Object.fromEntries(
		fieldsOf(layout).map((field) => [
			field.name,
			String(
				values[field.name] ??
					(field.name === 'port' ? defaultPort(layout, values) : field.value) ??
					''
			)
		])
	);
	if (layout.scheme) {
		for (const [field, fallback] of Object.entries(STACK_DEFAULTS)) {
			initial[field as BuilderField] = values[field as BuilderField] ?? fallback;
		}
		for (const [field, value] of Object.entries(values)) {
			if (isOption(field)) initial[field as BuilderField] = value;
		}
	}
	return initial;
}

// Changes what the proxy is carried over; the port follows the default while it still holds it.
export function changeStack(
	layout: ProxyLayout,
	values: BuilderValues,
	patch: Partial<Record<StackField, string>>
): BuilderValues {
	const next = { ...values, ...patch };
	if (values.port === defaultPort(layout, values)) next.port = defaultPort(layout, next);
	return next;
}

const joinLayers = (layers: string[]) => ({ layers: layers.join('+') });

export const addLayer = (layout: ProxyLayout, values: BuilderValues, name: string) =>
	changeStack(layout, values, joinLayers([...stackOf(values), name]));

export const setLayer = (layout: ProxyLayout, values: BuilderValues, index: number, name: string) =>
	changeStack(layout, values, joinLayers(stackOf(values).with(index, name)));

export const removeLayer = (layout: ProxyLayout, values: BuilderValues, index: number) =>
	changeStack(layout, values, joinLayers(stackOf(values).toSpliced(index, 1)));

export function moveLayer(
	layout: ProxyLayout,
	values: BuilderValues,
	index: number,
	offset: -1 | 1
) {
	const layers = stackOf(values);
	const target = index + offset;
	if (target < 0 || target >= layers.length) return values;
	[layers[index], layers[target]] = [layers[target], layers[index]];
	return changeStack(layout, values, joinLayers(layers));
}

// Another protocol keeps what the proxy is carried over and the options of its layers, and starts from that
// layout's own defaults otherwise.
export function switchLayout(
	from: ProxyLayout,
	values: BuilderValues,
	to: ProxyLayout
): BuilderValues {
	if (!from.scheme || !to.scheme) return initialValues(to);
	const kept: BuilderValues = Object.fromEntries(
		Object.keys(STACK_DEFAULTS).map((field) => [field, values[field as BuilderField]])
	);
	for (const entry of stackOptions(from, values)) {
		if (entry.index < 0) continue;
		for (const option of entry.options) {
			kept[optionField(option.key)] = values[optionField(option.key)];
		}
	}
	return initialValues(to, kept);
}

export interface BuiltURL {
	url: string;
	valid: boolean;
	hint: Extract<
		MessageKey,
		| 'builderHint'
		| 'builderShadowsocksHint'
		| 'builderCommandHint'
		| 'builderPathHint'
		| 'builderUDPHint'
	> | null;
	// Why the layers do not fit, when they do not.
	stack: StackError | null;
}

const commandFieldOf = (layout: ProxyLayout) =>
	layout.inputs.find((field) => field.name === 'command');

const spanScheme = (layout: ProxyLayout) =>
	layout.inputs.find((field) => field.kind === 'span')?.value ?? '';

const escape = (char: string) =>
	Array.from(
		new TextEncoder().encode(char),
		(byte) => '%' + byte.toString(16).toUpperCase().padStart(2, '0')
	).join('');

// A URL keeps the characters it can carry as they are, so the preview reads as typed: a query value escapes only
// what would end or split it (% & # + ;) and control characters.
export const queryPart = (value: string): string =>
	value.replace(/[%&#+;\u0000-\u001f\u007f]/g, escape);

// A username or password escapes all but the characters Go reads in userinfo as they are; a username also escapes ':'.
const userinfoPart = (value: string, colon: boolean) =>
	encodeURIComponent(value).replace(/%(24|2C|3D|3A)/g, (match, hex: string) =>
		hex === '3A' && !colon ? match : decodeURIComponent(match)
	);
const userPart = (value: string) => userinfoPart(value, false);
const passwordPart = (value: string) => userinfoPart(value, true);

export function buildURL(layout: ProxyLayout, values: BuilderValues): BuiltURL {
	const commandField = commandFieldOf(layout);
	if (commandField) {
		const command = (values.command || '').trim();
		const valid = Boolean(command || commandField.option);
		return {
			url: spanScheme(layout) + command,
			valid,
			hint: valid ? null : 'builderCommandHint',
			stack: null
		};
	}
	const shadowsocks = layout.name === 'shadowsocks';
	const username = values.username || '';
	const password = values.password || '';
	const encrypto = values.encrypto || '';
	const userinfo = shadowsocks
		? userPart(encrypto) + ':' + passwordPart(password) + '@'
		: username || password
			? userPart(username) + (password ? ':' + passwordPart(password) : '') + '@'
			: '';
	const scheme = layout.scheme ? schemeOf(layout, values) + '://' : spanScheme(layout);
	const stack = layout.scheme
		? checkStack(layout.scheme, stackOf(values), values.network ?? '')
		: null;
	const query: string[] = [];
	for (const entry of stackOptions(layout, values)) {
		for (const option of entry.options) {
			const value = (values[optionField(option.key)] ?? '').trim();
			if (!value) continue;
			query.push(option.key + '=' + (option.kind === 'bool' ? 'true' : queryPart(value)));
		}
	}
	const extra = (values.extra ?? '').trim().replace(/^[?&]+/, '');
	if (layout.scheme && extra) query.push(extra);
	const search = query.length ? '?' + query.join('&') : '';
	// ssh carries UDP through a relay or a command, not both.
	const udpBoth = Boolean(
		values[optionField('udp_relay')] && values[optionField('udp_command')]?.trim()
	);
	const credentialsOK = !(shadowsocks && (!encrypto || !password)) && !udpBoth;
	const credentialsHint = udpBoth
		? 'builderUDPHint'
		: shadowsocks
			? 'builderShadowsocksHint'
			: null;
	if (layout.scheme && pathAddress(values)) {
		const path = (values.path || '').trim();
		const addressOK = path.startsWith('/');
		const valid = addressOK && credentialsOK && !stack;
		return {
			url: scheme + userinfo + path + search,
			valid,
			hint: addressOK ? (credentialsOK ? null : credentialsHint) : 'builderPathHint',
			stack
		};
	}
	let host = (values.host || '').trim();
	if (host.includes(':') && !(host.startsWith('[') && host.endsWith(']'))) host = '[' + host + ']';
	const port = values.port || defaultPort(layout, values);
	const url = scheme + userinfo + host + ':' + port + search;
	const validPort = /^\d+$/.test(port) && Number(port) >= 1 && Number(port) <= 65535;
	const addressOK = Boolean(host) && validPort && credentialsOK;
	return {
		url,
		valid: addressOK && !stack,
		hint: addressOK ? null : (credentialsHint ?? 'builderHint'),
		stack
	};
}

const decode = (value: string) => {
	try {
		return decodeURIComponent(value);
	} catch {
		return value;
	}
};

// Splits a scheme into its proxy, layers and network; null when a token is not one the builder knows.
function parseScheme(scheme: string): { layout: ProxyLayout; values: BuilderValues } | null {
	const tokens = scheme.toLowerCase().split('+');
	if (tokens[0] === 'https') tokens.splice(0, 1, 'http', 'tls');
	const layout = layoutForScheme(tokens[0]);
	if (!layout) return null;
	const values: BuilderValues = { layers: '', network: '' };
	const rest = tokens.slice(1);
	if (rest.length && catalog.networks.some((network) => network.name === rest[rest.length - 1])) {
		values.network = rest.pop();
	}
	if (!rest.every((name) => adapterOf(name))) return null;
	values.layers = rest.join('+');
	return { layout, values };
}

// Reads the options of the stack's layers, keeping the others in extra as they were written.
function parseQuery(layout: ProxyLayout, raw: string, values: BuilderValues) {
	const known = new Map<string, LayerOption>();
	for (const [, spec] of entriesOf(layout, values)) {
		for (const option of spec.options ?? []) known.set(option.key, option);
	}
	const extra: string[] = [];
	for (const pair of raw.split('&').filter(Boolean)) {
		const [key, value = ''] = pair.split(/=(.*)/s).map((part) => decode(part.replace(/\+/g, ' ')));
		const option = known.get(key);
		if (!option) extra.push(pair);
		else if (option.kind === 'bool') values[optionField(key)] = value === 'true' ? 'true' : '';
		else values[optionField(key)] = value;
	}
	values.extra = extra.join('&');
}

export function parseURL(value: string): { layout: ProxyLayout; values: BuilderValues } | null {
	const colon = value.indexOf(':');
	const opaque = colon > 0 ? layoutFor(value.slice(0, colon)) : undefined;
	if (opaque && commandFieldOf(opaque)) {
		return { layout: opaque, values: { command: value.slice(colon + 1) } };
	}
	const scheme = /^([a-z][a-z\d+.-]*):\/\//i.exec(value);
	if (!scheme) return null;
	const parsed = parseScheme(scheme[1]);
	if (!parsed) return null;
	const { layout, values } = parsed;
	if (pathAddress(values)) {
		// ssh+unix://user@/run/proxy.sock: the address is the path, which URL would not read without a host.
		const rest = value.slice(scheme[0].length);
		const query = rest.indexOf('?');
		const address = query < 0 ? rest : rest.slice(0, query);
		const slash = address.indexOf('/');
		if (slash < 0) return null;
		const userinfo = address.slice(0, slash);
		const at = userinfo.lastIndexOf('@');
		const [username, password = ''] = at < 0 ? [''] : userinfo.slice(0, at).split(/:(.*)/s);
		values.username = decode(username);
		values.password = decode(password);
		values.encrypto = values.username;
		values.path = decode(address.slice(slash));
		parseQuery(layout, query < 0 ? '' : rest.slice(query + 1), values);
		return { layout, values };
	}
	let url: URL;
	try {
		url = new URL(value);
	} catch {
		return null;
	}
	values.username = decode(url.username);
	values.password = decode(url.password);
	values.host = url.hostname;
	values.port = url.port || undefined;
	values.encrypto = values.username;
	// The query as written: URL would escape the characters the builder leaves as they are.
	const question = value.indexOf('?');
	parseQuery(layout, question < 0 ? '' : value.slice(question + 1).split('#')[0], values);
	return { layout, values };
}
