import rawLayouts from './data/proxy_layouts.json';
import type { MessageKey } from './i18n/en';

export type LayoutInputKind = 'span' | 'text' | 'password' | 'select' | 'file';
export type BuilderField =
	| 'username'
	| 'password'
	| 'host'
	| 'port'
	| 'identity'
	| 'encrypto'
	| 'command'
	| 'path'
	| LayerField;

// The layers a proxy is carried over, written after it in the scheme: socks5+zstd+tls://.
export type LayerField =
	'transport' | 'compression' | 'tlsServerName' | 'tlsCAFile' | 'tlsSkipVerify';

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
	// A proxy that may run over TLS, QUIC or a unix socket, compressed or not.
	layers?: boolean;
}

export type BuilderValues = Partial<Record<BuilderField, string | undefined>>;

export const layouts = rawLayouts as ProxyLayout[];

export const TRANSPORTS = ['tcp', 'tls', 'quic', 'unix'] as const;
export const COMPRESSIONS = ['', 'snappy', 'lz4', 'zstd'] as const;
export type Transport = (typeof TRANSPORTS)[number];

const ALIASES: Record<string, string> = { ss: 'shadowsocks', cmd: 'command', nc: 'netcat' };
// The scheme each layered layout is written with.
const SCHEMES: Record<string, string> = { shadowsocks: 'ss' };

export function layoutFor(protocol: string): ProxyLayout | undefined {
	const name = protocol.toLowerCase();
	return layouts.find((layout) => layout.name === (ALIASES[name] ?? name));
}

export const fieldsOf = (layout: ProxyLayout): (LayoutInput & { name: BuilderField })[] =>
	layout.inputs.filter(
		(input): input is LayoutInput & { name: BuilderField } => input.kind !== 'span'
	);

// The fields of the address: host and port, or the socket path of a proxy over a unix socket.
export function addressFieldsOf(
	layout: ProxyLayout,
	values: BuilderValues
): (LayoutInput & { name: BuilderField })[] {
	const fields = fieldsOf(layout);
	if (!layout.layers || values.transport !== 'unix') return fields;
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

const tls = (values: BuilderValues) => values.transport === 'tls' || values.transport === 'quic';

// The layer fields shown for values: TLS options only over TLS or QUIC.
export function layerFieldsOf(layout: ProxyLayout, values: BuilderValues): LayerField[] {
	if (!layout.layers) return [];
	const fields: LayerField[] = ['transport', 'compression'];
	if (tls(values)) fields.push('tlsServerName', 'tlsCAFile', 'tlsSkipVerify');
	return fields;
}

const layoutPort = (layout: ProxyLayout) =>
	layout.inputs.find((field) => field.name === 'port')?.value ?? '';

// HTTP over TLS alone is https://, whose port is 443.
export function defaultPort(layout: ProxyLayout, values: BuilderValues): string {
	if (layout.name === 'http' && values.transport === 'tls' && !values.compression) return '443';
	return layoutPort(layout);
}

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
	if (layout.layers) {
		initial.transport = values.transport || 'tcp';
		initial.compression = values.compression ?? '';
		initial.path = values.path ?? '';
		initial.tlsServerName = values.tlsServerName ?? '';
		initial.tlsCAFile = values.tlsCAFile ?? '';
		initial.tlsSkipVerify = values.tlsSkipVerify ?? '';
	}
	return initial;
}

// Moves the port along with the transport while it still holds the default, as 80 becomes 443 for https.
export function changeLayer(
	layout: ProxyLayout,
	values: BuilderValues,
	field: LayerField,
	value: string
): BuilderValues {
	const next = { ...values, [field]: value };
	if (values.port === defaultPort(layout, values)) next.port = defaultPort(layout, next);
	return next;
}

export interface BuiltURL {
	url: string;
	valid: boolean;
	hint: Extract<
		MessageKey,
		'builderHint' | 'builderShadowsocksHint' | 'builderCommandHint' | 'builderPathHint'
	> | null;
}

const commandFieldOf = (layout: ProxyLayout) =>
	layout.inputs.find((field) => field.name === 'command');

const spanScheme = (layout: ProxyLayout) =>
	layout.inputs.find((field) => field.kind === 'span')?.value ?? '';

// The scheme of a layered proxy: the proxy, its compression, then TLS or QUIC, then unix.
function layeredScheme(layout: ProxyLayout, values: BuilderValues): string {
	const tokens = [SCHEMES[layout.name] ?? layout.name];
	if (values.compression) tokens.push(values.compression);
	if (values.transport && values.transport !== 'tcp') tokens.push(values.transport);
	const scheme = tokens.join('+');
	return scheme === 'http+tls' ? 'https' : scheme;
}

export function buildURL(layout: ProxyLayout, values: BuilderValues): BuiltURL {
	const commandField = commandFieldOf(layout);
	if (commandField) {
		const command = (values.command || '').trim();
		const valid = Boolean(command || commandField.option);
		return { url: spanScheme(layout) + command, valid, hint: valid ? null : 'builderCommandHint' };
	}
	const enc = encodeURIComponent;
	const shadowsocks = layout.name === 'shadowsocks';
	const username = values.username || '';
	const password = values.password || '';
	const encrypto = values.encrypto || '';
	const userinfo = shadowsocks
		? enc(encrypto) + ':' + enc(password) + '@'
		: username || password
			? enc(username) + (password ? ':' + enc(password) : '') + '@'
			: '';
	const scheme = layout.layers ? layeredScheme(layout, values) + '://' : spanScheme(layout);
	const query: string[] = [];
	if (layout.name === 'ssh' && values.identity) query.push('identity_file=' + enc(values.identity));
	if (layout.layers && tls(values)) {
		if (values.tlsServerName) query.push('tls_server_name=' + enc(values.tlsServerName.trim()));
		if (values.tlsCAFile) query.push('tls_ca_file=' + enc(values.tlsCAFile));
		if (values.tlsSkipVerify) query.push('tls_skip_verify=true');
	}
	const search = query.length ? '?' + query.join('&') : '';
	const credentialsOK = !(shadowsocks && (!encrypto || !password));
	const credentialsHint = shadowsocks ? 'builderShadowsocksHint' : null;
	if (layout.layers && values.transport === 'unix') {
		const path = (values.path || '').trim();
		const valid = path.startsWith('/') && credentialsOK;
		return {
			url: scheme + userinfo + path + search,
			valid,
			hint: valid ? null : !path.startsWith('/') ? 'builderPathHint' : credentialsHint
		};
	}
	let host = (values.host || '').trim();
	if (host.includes(':') && !(host.startsWith('[') && host.endsWith(']'))) host = '[' + host + ']';
	const port = values.port || defaultPort(layout, values);
	const url = scheme + userinfo + host + ':' + port + search;
	const validPort = /^\d+$/.test(port) && Number(port) >= 1 && Number(port) <= 65535;
	const valid = Boolean(host) && validPort && credentialsOK;
	return { url, valid, hint: valid ? null : (credentialsHint ?? 'builderHint') };
}

const decode = (value: string) => {
	try {
		return decodeURIComponent(value);
	} catch {
		return value;
	}
};

// Splits a layered scheme into its proxy and layers; null when a token is not one the builder offers.
function parseScheme(scheme: string): { layout: ProxyLayout; values: BuilderValues } | null {
	const tokens = scheme.toLowerCase().split('+');
	if (tokens[0] === 'https') tokens.splice(0, 1, 'http', 'tls');
	const layout = layoutFor(tokens[0]);
	if (!layout || (tokens.length > 1 && !layout.layers)) return null;
	const values: BuilderValues = {};
	for (const token of tokens.slice(1)) {
		if (
			(COMPRESSIONS as readonly string[]).includes(token) &&
			!values.compression &&
			!values.transport
		) {
			values.compression = token;
		} else if (
			(TRANSPORTS as readonly string[]).includes(token) &&
			token !== 'tcp' &&
			!values.transport
		) {
			values.transport = token;
		} else {
			return null;
		}
	}
	return { layout, values };
}

function parseQuery(search: URLSearchParams, values: BuilderValues) {
	values.identity = search.get('identity_file') ?? '';
	values.tlsServerName = search.get('tls_server_name') ?? '';
	values.tlsCAFile = search.get('tls_ca_file') ?? '';
	values.tlsSkipVerify = search.get('tls_skip_verify') === 'true' ? 'true' : '';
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
	if (values.transport === 'unix') {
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
		parseQuery(new URLSearchParams(query < 0 ? '' : rest.slice(query + 1)), values);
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
	parseQuery(url.searchParams, values);
	if (!layout.layers) {
		for (const key of ['tlsServerName', 'tlsCAFile', 'tlsSkipVerify'] as const) delete values[key];
	}
	return { layout, values };
}
