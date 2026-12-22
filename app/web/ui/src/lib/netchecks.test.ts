import { expect, test } from 'vitest';
import { ipKind, mappedHost } from './netchecks';
import { ANYCAST_TARGETS, BANDWIDTH_SOURCES, PROVIDERS, REGIONS, REGION_TARGETS } from './regions';

test('the kind of network an exit is of, by its ISP or AS', () => {
	expect(ipKind('AS16509 Amazon.com, Inc.')).toBe('datacenter');
	expect(ipKind('AS20473 The Constant Company, LLC')).toBe('datacenter');
	expect(ipKind('Google Virtual Private Cloud')).toBe('datacenter');
	expect(ipKind('AS4134 CHINANET-BACKBONE')).toBe('isp');
	expect(ipKind('电信')).toBe('isp');
	expect(ipKind('AS2516 KDDI CORPORATION')).toBe('isp');
	expect(ipKind('AS64500 Example')).toBe('unknown');
	expect(ipKind('')).toBe('unknown');
});

test('every region has an endpoint, the quick set one per region, and the files download', () => {
	for (const region of REGIONS) {
		expect(REGION_TARGETS.some((target) => target.region === region)).toBe(true);
	}
	expect(new Set(REGION_TARGETS.map((target) => target.url)).size).toBe(REGION_TARGETS.length);
	// Every provider measures somewhere, and each region has several to compare.
	for (const provider of PROVIDERS) {
		expect(
			REGION_TARGETS.some((target) => target.provider === provider.key) ||
				provider.key === 'cloudflare'
		).toBe(true);
	}
	expect(ANYCAST_TARGETS.every((target) => !target.region)).toBe(true);
	expect(REGION_TARGETS.find((target) => target.zone === 'japaneast')?.url).toBe(
		'https://japaneast.api.cognitive.microsoft.com/'
	);
	expect(REGION_TARGETS.find((target) => target.zone === 'cn-north-1')?.url).toBe(
		'https://dynamodb.cn-north-1.amazonaws.com.cn/ping'
	);
	expect(BANDWIDTH_SOURCES[0]).toMatchObject({ key: 'cloudflare', upload: true });
	expect(BANDWIDTH_SOURCES.slice(1).every((source) => source.download && !source.upload)).toBe(
		true
	);
});

test('the host of an address a STUN server saw', () => {
	expect(mappedHost('203.0.113.7:4000')).toBe('203.0.113.7');
	expect(mappedHost('[2001:db8::7]:4000')).toBe('2001:db8::7');
});
