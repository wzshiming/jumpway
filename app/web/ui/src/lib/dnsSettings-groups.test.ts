import { describe, expect, test } from 'vitest';
import {
	dnsDraftFrom,
	dnsGroupsDraftFrom,
	dnsGroupsNormal,
	dnsSnapshot,
	newDNSGroupDraft,
	readDNS,
	readDNSGroups,
	VIA_DIRECT,
	VIA_OWN,
	viaRule,
	type DNSGroupDraft,
	type DNSGroupErrors
} from './dnsSettings';
import type { DNSChange, DNSGroup } from './types';

const read = (drafts: DNSGroupDraft[]) => {
	const result = readDNSGroups(drafts);
	if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
	return { groups: result.groups, renamed: result.renamed };
};
const errorsOf = (drafts: DNSGroupDraft[]): DNSGroupErrors[] => {
	const result = readDNSGroups(drafts);
	return drafts.map((draft) => (result.ok ? {} : (result.errors[draft.id] ?? {})));
};
const draft = (fields: Partial<DNSGroupDraft>): DNSGroupDraft => ({
	...newDNSGroupDraft(),
	...fields
});

describe('the DNS rows', () => {
	test('every stored group reads back unchanged, and none is renamed', () => {
		const groups: DNSGroup[] = [
			{ name: 'remote', default: true, servers: ['tls://dns.google', '8.8.8.8'] },
			{ name: 'local', servers: ['udp://192.168.1.1'], direct: true, idle: 3 },
			{ name: 'via', servers: ['tcp://1.1.1.1'], rule: 'proxy' }
		];
		const drafts = dnsGroupsDraftFrom(groups);
		expect(drafts.map((entry) => entry.via)).toEqual([VIA_OWN, VIA_DIRECT, viaRule('proxy')]);
		expect(drafts.map((entry) => entry.isDefault)).toEqual([true, false, false]);
		expect(read(drafts)).toEqual({ groups, renamed: {} });
		expect(dnsGroupsDraftFrom(null)).toEqual([]);
	});

	test('a group renamed tells its old name, for the rules that name it to follow; a new one does not', () => {
		const [remote, local] = dnsGroupsDraftFrom([
			{ name: 'remote', servers: ['8.8.8.8'] },
			{ name: 'local', servers: ['1.1.1.1'] }
		]);
		remote.name = 'local';
		local.name = 'remote';
		const added = draft({ name: 'new', servers: '9.9.9.9' });
		expect(read([remote, local, added])).toEqual({
			groups: [
				{ name: 'local', servers: ['8.8.8.8'] },
				{ name: 'remote', servers: ['1.1.1.1'] },
				{ name: 'new', servers: ['9.9.9.9'] }
			],
			renamed: { remote: 'local', local: 'remote' }
		});
	});

	test('the rows read as Validate checks dns.groups', () => {
		const rows = [
			draft({ name: '', servers: '1.1.1.1' }),
			draft({ name: ' g', servers: '1.1.1.1' }),
			// Any name is a name, and no server asks the one each captured query was sent to.
			draft({ name: 'default', servers: '' }),
			draft({ name: 'g', servers: 'dns.example' }),
			draft({ name: 'h', servers: '1.1.1.1\n1.1.1.1' }),
			draft({ name: 'i', servers: '1.1.1.1', idle: '-1' })
		];
		expect(errorsOf(rows)).toEqual([
			{ name: 'dnsGroupNameRequired' },
			{ name: 'dnsGroupNameSpaces' },
			{},
			{ servers: 'dnsServersInvalid' },
			{ servers: 'dnsServersRepeated' },
			{ idle: 'idleInvalid' }
		]);
	});

	test('the rows leave out their ids and the names they had, and the blank lines of the servers', () => {
		const [stored] = dnsGroupsDraftFrom([{ name: 'g', servers: ['1.1.1.1', '8.8.8.8'] }]);
		const copy = { ...draft({}), name: 'g', servers: '1.1.1.1\n\n 8.8.8.8 \n' };
		expect(dnsGroupsNormal([copy])).toEqual(dnsGroupsNormal([stored]));
		expect(dnsGroupsNormal([{ ...copy, via: VIA_DIRECT }])).not.toEqual(dnsGroupsNormal([stored]));
	});
});

describe('the DNS with its groups', () => {
	test('the groups go with the renames, and only when there are any', () => {
		const stored = {
			groups: [
				{ name: 'main', default: true, servers: ['1.1.1.1'] },
				{ name: 'remote', servers: ['tls://dns.google'] }
			]
		};
		const dns = dnsDraftFrom(stored);
		const saved = (result: ReturnType<typeof readDNS>): DNSChange => {
			if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
			return result.dns;
		};
		expect(saved(readDNS(dns))).toEqual(stored);
		expect(dnsSnapshot(dnsDraftFrom(stored))).toBe(dnsSnapshot(dns));
		dns.groups[1].name = 'google';
		expect(dnsSnapshot(dns)).not.toBe(dnsSnapshot(dnsDraftFrom(stored)));
		expect(saved(readDNS(dns))).toEqual({
			groups: [
				{ name: 'main', default: true, servers: ['1.1.1.1'] },
				{ name: 'google', servers: ['tls://dns.google'] }
			],
			renamed: { remote: 'google' }
		});
		dns.groups = [];
		expect(saved(readDNS(dns))).toEqual({});
	});

	test('a group that does not read keeps the DNS from saving, its errors by row', () => {
		const dns = dnsDraftFrom({});
		dns.groups = [draft({ name: 'g', servers: 'nonsense' })];
		const result = readDNS(dns);
		expect(result).toEqual({
			ok: false,
			errors: { dnsGroups: { [dns.groups[0].id]: { servers: 'dnsServersInvalid' } } }
		});
	});

	test('each DNS has hosts of its own', () => {
		const stored = {
			groups: [
				{
					name: 'main',
					default: true,
					servers: ['1.1.1.1'],
					hosts: { 'nas.lan': ['192.168.1.2'] }
				},
				{
					name: 'lan',
					servers: ['192.168.1.1'],
					hosts: { 'tv.lan': ['192.168.1.3', 'fd00::3'] },
					system_hosts: true
				}
			]
		};
		const dns = dnsDraftFrom(stored);
		expect(dns.groups[0]).toMatchObject({ hosts: 'nas.lan 192.168.1.2', systemHosts: '' });
		expect(dns.groups[1]).toMatchObject({ hosts: 'tv.lan 192.168.1.3 fd00::3', systemHosts: 'on' });
		const saved = (draft: typeof dns): DNSChange => {
			const result = readDNS(draft);
			if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
			return result.dns;
		};
		expect(saved(dns)).toEqual(stored);
		// A line of a hosts file reads as well, and the edit makes the draft dirty.
		dns.groups[1].hosts = '192.168.1.4 tv.lan';
		expect(dnsSnapshot(dns)).not.toBe(dnsSnapshot(dnsDraftFrom(stored)));
		expect(saved(dns).groups?.[1].hosts).toEqual({ 'tv.lan': ['192.168.1.4'] });
		dns.groups[1].hosts = 'tv.lan';
		expect(readDNS(dns)).toEqual({
			ok: false,
			errors: { dnsGroups: { [dns.groups[1].id]: { hosts: 'dnsHostsInvalid' } } }
		});
	});
});

describe('the hosts files of a DNS', () => {
	test('read back as stored, each by its place, and marked when one does not read', () => {
		const stored: DNSGroup = {
			name: 'main',
			servers: ['1.1.1.1'],
			hosts_files: [
				{ url: 'https://hosts.example/blocklist', update_interval: '12h', download_rule: 'office' },
				{ file: './hosts.d/lan' },
				// Downloaded directly whatever the download rule of the configuration.
				{ url: 'https://hosts.example/lan', download_direct: true }
			]
		};
		const [row] = dnsGroupsDraftFrom([stored]);
		expect(row.hostsFiles.map((file) => [file.kind, file.saved])).toEqual([
			['url', 0],
			['file', 1],
			['url', 2]
		]);
		expect(read([row]).groups).toEqual([stored]);
		expect(dnsGroupsNormal([row])[0].hostsFiles).toEqual(stored.hosts_files);
		// A row without hosts files saves none.
		expect(read([draft({ name: 'plain' })]).groups[0].hosts_files).toBeUndefined();

		row.hostsFiles[0].url = 'hosts.example/blocklist';
		row.hostsFiles[1].file = ' ';
		expect(errorsOf([row])).toEqual([
			{
				hostsFiles: {
					[row.hostsFiles[0].id]: 'listURLInvalid',
					[row.hostsFiles[1].id]: 'listFileRequired'
				}
			}
		]);
	});
});
