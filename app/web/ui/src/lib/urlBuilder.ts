import type { MessageKey } from './i18n.svelte';
import {
	adapterOf,
	catalog,
	checkStack,
	entriesOf,
	fieldsOf,
	layoutFor,
	layoutForScheme,
	optionField,
	pathAddress,
	stackOf,
	stackOptions,
	type BuilderField,
	type BuilderValues,
	type LayerOption,
	type ProxyLayout,
	type StackError,
	type StackField,
	type StackOptions
} from './urlBuilderCatalog';

// Reads a proxy URL into the builder's values, edits them, and writes them back as a URL. What each proxy and layer
// takes lives in urlBuilderCatalog.ts, re-exported here for the dialog and the tests.
export {
	addressFieldsOf,
	catalog,
	checkStack,
	fieldsOf,
	fittingLayer,
	layoutFor,
	layouts,
	optionField,
	protocolLabel,
	stackOf,
	stackOptions,
	type BuilderValues,
	type LayerOption,
	type ProxyLayout,
	type StackError,
	type StackOptions
} from './urlBuilderCatalog';

// The scheme of a layered proxy; HTTP straight over TLS is https, as permuteproxy writes it.
function schemeOf(layout: ProxyLayout, values: BuilderValues): string {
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

// Names an entry of stackOptions, for whether its options show.
export const optionsKey = (entry: Pick<StackOptions, 'index' | 'name'>): string =>
	`${entry.index}:${entry.name}`;

// The entries whose options show at first: those whose options the URL sets.
export const openOptions = (layout: ProxyLayout, values: BuilderValues): Record<string, boolean> =>
	Object.fromEntries(
		stackOptions(layout, values).map((entry) => [
			optionsKey(entry),
			entry.options.some((option) => values[optionField(option.key)])
		])
	);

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

interface BuiltURL {
	url: string;
	valid: boolean;
	hint: Extract<
		MessageKey,
		| 'builderHint'
		| 'builderHostHint'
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
const queryPart = (value: string): string => value.replace(/[%&#+;\u0000-\u001f\u007f]/g, escape);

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
	// The server's URL parser refuses a host with a space; say so here rather than at save.
	const spaced = /\s/.test(host);
	const addressOK = Boolean(host) && !spaced && validPort && credentialsOK;
	return {
		url,
		valid: addressOK && !stack,
		hint: addressOK ? null : spaced ? 'builderHostHint' : (credentialsHint ?? 'builderHint'),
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

// What Go's strconv.ParseBool reads as true, as permuteproxy reads a switch option; any other
// value leaves the switch off there.
const TRUE_VALUES = new Set(['1', 't', 'T', 'TRUE', 'true', 'True']);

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
		else if (option.kind === 'bool')
			values[optionField(key)] = TRUE_VALUES.has(value) ? 'true' : '';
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
