import { describe, expect, test } from 'vitest';
import { openOptions, optionsKey } from './urlBuilder';
import { fittingLayer, layoutFor, protocolLabel, type ProxyLayout } from './urlBuilderCatalog';

const layout = (name: string): ProxyLayout => {
	const found = layoutFor(name);
	if (!found) throw new Error('missing layout ' + name);
	return found;
};

describe('protocolLabel', () => {
	test('names a proxy by its scheme, adding the layout name where the scheme is short for it', () => {
		expect(protocolLabel(layout('http'))).toBe('http');
		expect(protocolLabel(layout('socks5h'))).toBe('socks5h');
		expect(protocolLabel(layout('shadowsocks'))).toBe('ss (shadowsocks)');
	});

	test('names a command client by its prefix', () => {
		expect(protocolLabel(layout('command'))).toBe('cmd: (command)');
		expect(protocolLabel(layout('netcat'))).toBe('nc: (netcat)');
		expect(protocolLabel(layout('exec'))).toBe('exec:');
	});
});

describe('fittingLayer', () => {
	test('adds TLS beneath a stream proxy', () => {
		expect(fittingLayer(layout('http'), { layers: '', network: '' })).toBe('tls');
		expect(fittingLayer(layout('http'), { layers: 'tls', network: 'tcp' })).toBe('tls');
	});

	test('adds the first layer the network can carry', () => {
		expect(fittingLayer(layout('http'), { layers: '', network: 'udp' })).toBe('quic');
	});

	test('falls back to TLS when no layer fits', () => {
		expect(fittingLayer(layout('http'), { layers: 'quic', network: '' })).toBe('tls');
	});
});

describe('openOptions', () => {
	test('opens the entries whose options the URL sets', () => {
		const ssh = layout('ssh');
		expect(openOptions(ssh, { layers: 'tls', 'opt.identity_file': '~/.ssh/id' })).toEqual({
			'-1:ssh': true,
			'0:tls': false
		});
		expect(openOptions(ssh, { layers: 'tls', 'opt.tls_skip_verify': 'true' })).toEqual({
			'-1:ssh': false,
			'0:tls': true
		});
	});

	test('has no entries for a command client', () => {
		expect(openOptions(layout('command'), { command: 'ssh -W %h:%p host' })).toEqual({});
	});

	test('keys an entry by its index and name', () => {
		expect(optionsKey({ index: -1, name: 'ssh' })).toBe('-1:ssh');
		expect(optionsKey({ index: 2, name: 'quic' })).toBe('2:quic');
	});
});
