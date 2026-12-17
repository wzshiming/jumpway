import { describe, expect, test } from 'vitest';
import golden from './data/proxy_chains.golden.json';
import {
	addLayer,
	addressFieldsOf,
	buildURL,
	catalog,
	changeStack,
	checkStack,
	defaultPort,
	fieldsOf,
	initialValues,
	layoutFor,
	layouts,
	moveLayer,
	parseURL,
	removeLayer,
	setLayer,
	stackOptions,
	switchLayout
} from './urlBuilder';

const layout = (name: string) => {
	const found = layoutFor(name);
	if (!found) throw new Error('missing layout ' + name);
	return found;
};

describe('layouts', () => {
	test('ship the ten protocols in order with ss/cmd/nc as aliases and https as http over TLS', () => {
		expect(layouts.map((entry) => entry.name)).toEqual([
			'http',
			'socks4',
			'socks4a',
			'socks5',
			'socks5h',
			'ssh',
			'shadowsocks',
			'command',
			'netcat',
			'exec'
		]);
		expect(layoutFor('ss')?.name).toBe('shadowsocks');
		expect(layoutFor('SOCKS5')?.name).toBe('socks5');
		for (const alias of ['cmd', 'CMD', 'command', 'Command']) {
			expect(layoutFor(alias)?.name).toBe('command');
		}
		for (const alias of ['nc', 'NC', 'netcat', 'NetCat']) {
			expect(layoutFor(alias)?.name).toBe('netcat');
		}
		expect(layoutFor('telnet')).toBeUndefined();
	});

	test('fields exclude spans and initial values apply defaults under prefill', () => {
		expect(fieldsOf(layout('ssh')).map((field) => field.name)).toEqual([
			'username',
			'password',
			'host',
			'port'
		]);
		const layers = {
			layers: '',
			network: '',
			path: '',
			extra: ''
		};
		expect(initialValues(layout('shadowsocks'))).toEqual({
			encrypto: 'aes-256-gcm',
			password: '',
			host: '',
			port: '8379',
			...layers
		});
		expect(initialValues(layout('http'), { host: 'h', port: undefined })).toEqual({
			username: '',
			password: '',
			host: 'h',
			port: '80',
			...layers
		});
	});

	test('command layouts expose a single command field with placeholders', () => {
		expect(fieldsOf(layout('command'))).toEqual([
			{ name: 'command', kind: 'text', placeholder: 'nc %h %p' }
		]);
		expect(fieldsOf(layout('netcat'))).toEqual([
			{
				name: 'command',
				kind: 'text',
				label: 'field.commandPrefix',
				option: true,
				placeholder: 'ssh jump'
			}
		]);
		expect(initialValues(layout('command'))).toEqual({ command: '' });
		expect(initialValues(layout('netcat'), { command: 'ssh jump' })).toEqual({
			command: 'ssh jump'
		});
	});
});

describe('buildURL goldens', () => {
	test('encodes credentials', () => {
		expect(
			buildURL(layout('socks5'), { username: 'u', password: 'p@ss', host: 'h', port: '1080' })
		).toEqual({ url: 'socks5://u:p%40ss@h:1080', valid: true, hint: null, stack: null });
	});

	test('shadowsocks puts the cipher in the userinfo and falls back to the default port', () => {
		expect(
			buildURL(layout('shadowsocks'), { encrypto: 'aes-256-gcm', password: 'secret', host: 'host' })
		).toEqual({ url: 'ss://aes-256-gcm:secret@host:8379', valid: true, hint: null, stack: null });
	});

	test('ssh appends an encoded identity_file', () => {
		expect(
			buildURL(layout('ssh'), {
				username: 'user',
				host: 'host',
				port: '22',
				'opt.identity_file': '~/.ssh/id_ed25519'
			}).url
		).toBe('ssh://user@host:22?identity_file=~/.ssh/id_ed25519');
		expect(buildURL(layout('ssh'), { host: 'host', port: '22' }).url).toBe('ssh://host:22');
	});

	test('brackets bare IPv6 hosts once', () => {
		expect(buildURL(layout('socks5'), { host: '::1', port: '1080' }).url).toBe(
			'socks5://[::1]:1080'
		);
		expect(buildURL(layout('socks5'), { host: ' [::1] ', port: '1080' }).url).toBe(
			'socks5://[::1]:1080'
		);
	});

	test('username-only layouts and password-only credentials', () => {
		expect(buildURL(layout('socks4'), { username: 'u', host: 'h', port: '1080' }).url).toBe(
			'socks4://u@h:1080'
		);
		expect(buildURL(layout('http'), { password: 'p', host: 'h' }).url).toBe('http://:p@h:80');
	});
});

describe('buildURL validation', () => {
	test('requires a host and a port within 1..65535', () => {
		const socks5 = layout('socks5');
		expect(buildURL(socks5, { host: '', port: '1080' }).valid).toBe(false);
		expect(buildURL(socks5, { host: 'h', port: 'abc' }).valid).toBe(false);
		expect(buildURL(socks5, { host: 'h', port: '0' }).valid).toBe(false);
		expect(buildURL(socks5, { host: 'h', port: '70000' }).valid).toBe(false);
		expect(buildURL(socks5, { host: 'h', port: '65535' }).valid).toBe(true);
		expect(buildURL(socks5, { host: 'h', port: '1' }).hint).toBeNull();
		expect(buildURL(socks5, { host: 'h', port: '' })).toMatchObject({
			url: 'socks5://h:1080',
			valid: true
		});
		expect(buildURL(socks5, { host: 'h', port: 'abc' }).hint).toBe('builderHint');
		// The server would refuse it at save.
		expect(buildURL(socks5, { host: 'my host', port: '1080' })).toMatchObject({
			valid: false,
			hint: 'builderHostHint'
		});
	});

	test('shadowsocks also needs a cipher and a password', () => {
		const ss = layout('shadowsocks');
		expect(buildURL(ss, { encrypto: 'aes-256-gcm', host: 'h', port: '1' })).toMatchObject({
			valid: false,
			hint: 'builderShadowsocksHint'
		});
		expect(buildURL(ss, { encrypto: '', password: 'x', host: 'h', port: '1' }).valid).toBe(false);
	});
});

describe('parseURL', () => {
	test('prefills every golden and round-trips through buildURL', () => {
		for (const golden of [
			'socks5://u:p%40ss@h:1080',
			'ss://aes-256-gcm:secret@host:8379',
			'ssh://user@host:22?identity_file=~/.ssh/id_ed25519',
			'socks5://[::1]:1080'
		]) {
			const parsed = parseURL(golden);
			expect(parsed).not.toBeNull();
			expect(buildURL(parsed!.layout, parsed!.values).url).toBe(golden);
		}
	});

	test('decodes credentials and reports the cipher for shadowsocks', () => {
		expect(parseURL('socks5://u:p%40ss@h:1080')).toEqual({
			layout: layout('socks5'),
			values: {
				username: 'u',
				password: 'p@ss',
				host: 'h',
				port: '1080',
				encrypto: 'u',
				layers: '',
				network: '',
				extra: ''
			}
		});
		expect(parseURL('ss://aes-256-gcm:secret@host:8379')?.values).toMatchObject({
			encrypto: 'aes-256-gcm',
			password: 'secret'
		});
	});

	test('missing ports stay undefined so the layout default applies', () => {
		expect(parseURL('http://h')?.values.port).toBeUndefined();
		expect(initialValues(layout('http'), parseURL('http://h')!.values).port).toBe('80');
	});

	test('keeps malformed percent-encodings verbatim instead of throwing', () => {
		expect(parseURL('socks5://%E0%A4%A:x@h:1080')?.values.username).toBe('%E0%A4%A');
	});

	test('returns null for unknown schemes and non-URLs', () => {
		expect(parseURL('telnet:ssh -W %h:%p jump')).toBeNull();
		expect(parseURL('not a url')).toBeNull();
		expect(parseURL('')).toBeNull();
		expect(parseURL(':')).toBeNull();
	});
});

describe('command layouts', () => {
	test('cmd: round-trips the raw command through parseURL and buildURL', () => {
		const parsed = parseURL('cmd:ssh -W %h:%p jump');
		expect(parsed?.layout.name).toBe('command');
		expect(parsed?.values.command).toBe('ssh -W %h:%p jump');
		expect(buildURL(parsed!.layout, parsed!.values)).toEqual({
			url: 'cmd:ssh -W %h:%p jump',
			valid: true,
			hint: null,
			stack: null
		});
	});

	test('buildURL writes the command raw, trimmed only at the ends', () => {
		const cmd = layout('command');
		expect(buildURL(cmd, { command: '  ssh -W %h:%p "my jump"  ' }).url).toBe(
			'cmd:ssh -W %h:%p "my jump"'
		);
		expect(buildURL(cmd, { command: 'a  b?c#d/é' }).url).toBe('cmd:a  b?c#d/é');
		expect(buildURL(cmd, { command: 'x', host: 'h', port: '22' }).url).toBe('cmd:x');
	});

	test('command requires a non-blank command while netcat does not', () => {
		const cmd = layout('command');
		expect(buildURL(cmd, {})).toEqual({
			url: 'cmd:',
			valid: false,
			hint: 'builderCommandHint',
			stack: null
		});
		expect(buildURL(cmd, { command: '   ' })).toEqual({
			url: 'cmd:',
			valid: false,
			hint: 'builderCommandHint',
			stack: null
		});
		const nc = layout('netcat');
		expect(buildURL(nc, {})).toEqual({ url: 'nc:', valid: true, hint: null, stack: null });
		expect(buildURL(nc, { command: ' ssh jump ' })).toEqual({
			url: 'nc:ssh jump',
			valid: true,
			hint: null,
			stack: null
		});
	});

	test('parseURL keeps the remainder verbatim and normalizes long aliases', () => {
		const raw = ' ssh  -W "%h:%p" %25 ?a=1#frag é ';
		expect(parseURL('cmd:' + raw)).toEqual({ layout: layout('command'), values: { command: raw } });
		expect(parseURL('CMD:x')?.layout.name).toBe('command');
		expect(parseURL('nc:')).toEqual({ layout: layout('netcat'), values: { command: '' } });
		for (const [input, url] of [
			['command:ssh -W %h:%p jump', 'cmd:ssh -W %h:%p jump'],
			['netcat:ssh jump', 'nc:ssh jump'],
			['NC:ssh jump', 'nc:ssh jump']
		]) {
			const parsed = parseURL(input)!;
			expect(buildURL(parsed.layout, parsed.values).url).toBe(url);
		}
	});
});

describe('protocol stacks', () => {
	test('judges every stack of up to two layers as permuteproxy does', () => {
		const judge = (scheme: string) => {
			const [proxy, ...rest] = scheme.split('+');
			const network = catalog.networks.some((entry) => entry.name === rest[rest.length - 1])
				? rest.pop()!
				: '';
			return checkStack(proxy, rest, network) === null;
		};
		expect(golden.valid.length + golden.invalid.length).toBeGreaterThan(1000);
		for (const scheme of golden.valid) expect(judge(scheme), scheme).toBe(true);
		for (const scheme of golden.invalid) expect(judge(scheme), scheme).toBe(false);
	});

	test('every layered layout has its planes in the catalog', () => {
		for (const layout of layouts.filter((entry) => entry.scheme)) {
			expect(catalog.proxies[layout.scheme!], layout.name).toBeDefined();
		}
	});

	test('reports the innermost layer that does not fit', () => {
		expect(checkStack('socks5', ['quic'], 'tcp')).toEqual({ layer: 'quic', plane: 'packet' });
		expect(checkStack('socks5', ['tls'], 'udp')).toEqual({ layer: 'tls', plane: 'stream' });
		expect(checkStack('http', ['zstd', 'quic'], '')).toBeNull();
		expect(checkStack('ss', [], 'udp')).toBeNull();
	});

	test('the scheme joins the proxy, its layers in order and the network', () => {
		const socks5 = layout('socks5');
		const base = { host: 'h', port: '1080' };
		expect(buildURL(socks5, base).url).toBe('socks5://h:1080');
		expect(buildURL(socks5, { ...base, layers: 'snappy+tls' }).url).toBe(
			'socks5+snappy+tls://h:1080'
		);
		expect(buildURL(socks5, { ...base, layers: 'tls+zstd+tls', network: 'tcp' }).url).toBe(
			'socks5+tls+zstd+tls+tcp://h:1080'
		);
		expect(
			buildURL(layout('shadowsocks'), {
				encrypto: 'aes-256-gcm',
				password: 'p',
				host: 'h',
				layers: 'lz4'
			}).url
		).toBe('ss+lz4://aes-256-gcm:p@h:8379');
	});

	test('a stack that does not fit is reported and cannot be used', () => {
		expect(
			buildURL(layout('socks5'), { host: 'h', port: '1', layers: 'quic', network: 'tcp' })
		).toEqual({
			url: 'socks5+quic+tcp://h:1',
			valid: false,
			hint: null,
			stack: { layer: 'quic', plane: 'packet' }
		});
	});

	test('layers are added, changed, moved and removed', () => {
		const socks5 = layout('socks5');
		let values = initialValues(socks5);
		values = addLayer(socks5, values, 'zstd');
		values = addLayer(socks5, values, 'tls');
		expect(values.layers).toBe('zstd+tls');
		values = moveLayer(socks5, values, 1, -1);
		expect(values.layers).toBe('tls+zstd');
		expect(moveLayer(socks5, values, 0, -1)).toBe(values);
		values = setLayer(socks5, values, 1, 'quic');
		expect(values.layers).toBe('tls+quic');
		values = removeLayer(socks5, values, 0);
		expect(values.layers).toBe('quic');
		values = removeLayer(socks5, values, 0);
		expect(values.layers).toBe('');
	});

	test('HTTP straight over TLS is https:// on 443, and the port follows the default', () => {
		const http = layout('http');
		expect(defaultPort(http, { layers: 'tls+zstd' })).toBe('443');
		expect(defaultPort(http, { layers: 'zstd+tls' })).toBe('80');
		expect(buildURL(http, { host: 'h', layers: 'tls' }).url).toBe('https://h:443');
		expect(buildURL(http, { host: 'h', layers: 'tls+zstd', network: 'tcp' }).url).toBe(
			'https+zstd+tcp://h:443'
		);
		const values = initialValues(http, { host: 'h' });
		const tls = addLayer(http, values, 'tls');
		expect(tls.port).toBe('443');
		expect(removeLayer(http, { ...tls, port: '8443' }, 0).port).toBe('8443');
		expect(removeLayer(http, tls, 0).port).toBe('80');
	});

	test('another protocol keeps the stack', () => {
		const values = { ...initialValues(layout('socks5')), layers: 'tls', network: 'tcp' };
		expect(switchLayout(layout('socks5'), values, layout('ssh'))).toMatchObject({
			layers: 'tls',
			network: 'tcp',
			port: '22'
		});
		expect(switchLayout(layout('socks5'), values, layout('command'))).toEqual({ command: '' });
	});

	test('layer options go in the query, only for layers in the stack', () => {
		const values = {
			host: 'h',
			port: '1080',
			'opt.tls_server_name': ' proxy.example ',
			'opt.tls_ca_file': '/etc/ca.pem',
			'opt.tls_skip_verify': 'true'
		};
		expect(buildURL(layout('socks5'), { ...values, layers: 'zstd+tls' }).url).toBe(
			'socks5+zstd+tls://h:1080?tls_server_name=proxy.example&tls_ca_file=/etc/ca.pem&tls_skip_verify=true'
		);
		expect(buildURL(layout('socks5'), { ...values, layers: 'zstd' }).url).toBe(
			'socks5+zstd://h:1080'
		);
		expect(
			buildURL(layout('ssh'), { ...values, port: '22', 'opt.identity_file': '~/k', layers: 'quic' })
				.url
		).toBe(
			'ssh+quic://h:22?identity_file=~/k&tls_server_name=proxy.example&tls_ca_file=/etc/ca.pem&tls_skip_verify=true'
		);
	});

	test('a switch option is on for every spelling permuteproxy reads as true, and off otherwise', () => {
		const skip = (value: string) =>
			parseURL(`socks5+tls://h:1080?tls_skip_verify=${value}`)?.values['opt.tls_skip_verify'];
		for (const value of ['1', 't', 'T', 'TRUE', 'true', 'True']) expect(skip(value)).toBe('true');
		for (const value of ['0', 'false', 'yes', '']) expect(skip(value)).toBe('');
		// Opened to change the port, the hop keeps skipping verification.
		const { layout: socks, values } = parseURL('socks5+tls://h:1080?tls_skip_verify=1')!;
		expect(buildURL(socks, { ...values, port: '1081' }).url).toBe(
			'socks5+tls://h:1081?tls_skip_verify=true'
		);
	});

	test('a unix network takes a path in place of host and port', () => {
		const ssh = layout('ssh');
		expect(addressFieldsOf(ssh, { network: 'unix' }).map((field) => field.name)).toEqual([
			'username',
			'password',
			'path'
		]);
		expect(buildURL(ssh, { network: 'unix', path: '/run/proxy.sock' })).toEqual({
			url: 'ssh+unix:///run/proxy.sock',
			valid: true,
			hint: null,
			stack: null
		});
		expect(
			buildURL(ssh, { network: 'unix', username: 'u', password: 'p', path: '/run/p.sock' }).url
		).toBe('ssh+unix://u:p@/run/p.sock');
		expect(buildURL(ssh, { network: 'unix', path: 'run/p.sock' })).toMatchObject({
			valid: false,
			hint: 'builderPathHint'
		});
		expect(
			buildURL(layout('socks5'), { layers: 'quic', network: 'unixgram', path: '/s' }).url
		).toBe('socks5+quic+unixgram:///s');
	});

	test('parseURL reads every layer back', () => {
		for (const url of [
			'socks5+snappy+tls://u:p@h:1080?tls_skip_verify=true',
			'http+zstd+quic+udp://h:8443?tls_server_name=proxy.example',
			'https://h:443',
			'https+zstd://h:443',
			'socks5+tls+zstd+tls://h:1',
			'ssh+unix:///run/proxy.sock',
			'ssh+unix://u:p%40ss@/run/proxy.sock?identity_file=~/k',
			'ss+lz4://aes-256-gcm:secret@host:8379',
			'exec:docker exec -i ctr'
		]) {
			const parsed = parseURL(url);
			expect(parsed, url).not.toBeNull();
			const values = initialValues(parsed!.layout, parsed!.values);
			expect(buildURL(parsed!.layout, values).url).toBe(url);
		}
		expect(parseURL('https://h')?.values).toMatchObject({ layers: 'tls', port: undefined });
		expect(initialValues(layout('http'), parseURL('https://h')!.values).port).toBe('443');
		expect(parseURL('ssh+unix://u:p%40ss@/run/proxy.sock')?.values).toMatchObject({
			username: 'u',
			password: 'p@ss',
			path: '/run/proxy.sock'
		});
	});

	test('parseURL refuses layers it does not know', () => {
		for (const url of [
			'socks5+bogus://h:1',
			'socks5+tcp+tls://h:1',
			'cmd+tls://h:1',
			'tls://h:1'
		]) {
			expect(parseURL(url), url).toBeNull();
		}
	});
});

describe('raw characters', () => {
	test('the URL keeps every character it can carry as typed, and reads back the same', () => {
		const ssh = layout('ssh');
		const values = {
			...initialValues(ssh),
			host: 'h',
			port: '22',
			username: 'me:x@y',
			password: "p@ss:$,=!'()* /é",
			'opt.identity_file': '~/.ssh/id é,[1]',
			'opt.udp_command': 'nc -u %h %p; echo a&b#c+d'
		};
		const { url } = buildURL(ssh, values);
		expect(url).toBe(
			"ssh://me%3Ax%40y:p%40ss:$,=!'()*%20%2F%C3%A9@h:22" +
				'?identity_file=~/.ssh/id é,[1]&udp_command=nc -u %25h %25p%3B echo a%26b%23c%2Bd'
		);
		const parsed = parseURL(url);
		expect(parsed?.values).toMatchObject({
			username: values.username,
			password: values.password,
			'opt.identity_file': values['opt.identity_file'],
			'opt.udp_command': values['opt.udp_command']
		});
	});
});

describe('layer options', () => {
	test('each option is listed once, under the outermost layer that takes it', () => {
		const values = { layers: 'tls+zstd+quic' };
		const entries = stackOptions(layout('ssh'), values);
		expect(
			entries.map((entry) => [
				entry.index,
				entry.name,
				entry.options.map((o) => o.key),
				entry.shared
			])
		).toEqual([
			[
				-1,
				'ssh',
				[
					'identity_file',
					'identity_data',
					'hostkey_file',
					'hostkey_data',
					'udp_relay',
					'udp_command'
				],
				null
			],
			[0, 'tls', ['tls_server_name', 'tls_ca_file', 'tls_skip_verify'], null],
			[1, 'zstd', [], null],
			[2, 'quic', [], '1']
		]);
		expect(stackOptions(layout('command'), {})).toEqual([]);
	});

	test('ssh options are written in order, and UDP takes a relay or a command', () => {
		const ssh = layout('ssh');
		const base = { host: 'h', port: '22' };
		expect(
			buildURL(ssh, {
				...base,
				'opt.hostkey_file': '~/.ssh/host.pub',
				'opt.udp_relay': 'python3'
			}).url
		).toBe('ssh://h:22?hostkey_file=~/.ssh/host.pub&udp_relay=python3');
		expect(
			buildURL(ssh, { ...base, 'opt.udp_relay': 'auto', 'opt.udp_command': 'nc -u %h %p' })
		).toMatchObject({ valid: false, hint: 'builderUDPHint' });
	});

	test('options of layers no longer in the stack are left out', () => {
		expect(
			buildURL(layout('socks5'), {
				host: 'h',
				port: '1',
				layers: 'zstd',
				'opt.tls_skip_verify': 'true'
			}).url
		).toBe('socks5+zstd://h:1');
	});

	test('unknown parameters are kept verbatim, after the known ones', () => {
		const url = 'ssh+tls://h:22?x_future=1&tls_skip_verify=true&identity_file=/k&y=a%20b';
		const parsed = parseURL(url)!;
		expect(parsed.values).toMatchObject({
			'opt.tls_skip_verify': 'true',
			'opt.identity_file': '/k',
			extra: 'x_future=1&y=a%20b'
		});
		expect(buildURL(parsed.layout, initialValues(parsed.layout, parsed.values)).url).toBe(
			'ssh+tls://h:22?identity_file=/k&tls_skip_verify=true&x_future=1&y=a%20b'
		);
	});

	test('another protocol keeps the options of the layers, not those of the proxy', () => {
		const values = {
			...initialValues(layout('ssh')),
			layers: 'tls',
			'opt.identity_file': '/k',
			'opt.tls_ca_file': '/ca.pem'
		};
		const next = switchLayout(layout('ssh'), values, layout('socks5'));
		expect(next['opt.tls_ca_file']).toBe('/ca.pem');
		expect(next['opt.identity_file']).toBeUndefined();
	});
});
