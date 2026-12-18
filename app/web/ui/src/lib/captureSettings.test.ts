import { describe, expect, test } from 'vitest';
import {
	parseMTU,
	parseSets,
	readTPROXY,
	readTUN,
	tproxyChanged,
	tproxyDraftFrom,
	tproxySnapshot,
	tunChanged,
	tunDraftFrom,
	tunSnapshot
} from './captureSettings';
import type { TPROXY, TUN } from './types';

const savedTUN = (tun: TUN | null) => {
	const result = readTUN(tunDraftFrom(tun));
	if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
	return result.tun;
};
const savedTPROXY = (tproxy: TPROXY | null) => {
	const result = readTPROXY(tproxyDraftFrom(tproxy));
	if (!result.ok) throw new Error('unexpected errors ' + JSON.stringify(result.errors));
	return result.tproxy;
};

describe('global TUN settings', () => {
	test('every stored setting reads back unchanged', () => {
		for (const tun of [
			{},
			{ name: 'utun9' },
			{
				name: 'jw0',
				addresses: ['10.99.0.1/24', 'fd00::1/64'],
				mtu: 1400,
				rules: ['pass->@office', 'reject:quic', 'tcp', 'udp'],
				sets: { office: ['203.0.113.0/24', '192.0.2.1'] },
				strict_routes: true,
				stack: 'mixed',
				fuse: { block: true }
			}
		] as TUN[]) {
			expect(savedTUN(tun), JSON.stringify(tun)).toEqual(tun);
		}
	});

	test('nothing stored drafts empty fields and saves an empty object', () => {
		for (const stored of [null, undefined, {}, { mtu: 0, addresses: null }]) {
			const draft = tunDraftFrom(stored);
			expect(draft).toEqual({
				name: '',
				addresses: '',
				mtu: '',
				rules: '',
				sets: '',
				strictRoutes: '',
				stack: 'gvisor',
				fuse: { block: false }
			});
			expect(readTUN(draft)).toEqual({ ok: true, tun: {} });
		}
	});

	test('an MTU out of range or not a number is an error', () => {
		for (const mtu of ['1279', '65536', '1500.5', 'x', '-1']) {
			expect(readTUN({ ...tunDraftFrom(null), mtu }), mtu).toEqual({
				ok: false,
				errors: { tunMTU: 'tunMTUInvalid' }
			});
		}
		expect(parseMTU(' 1280 ')).toBe(1280);
		expect(parseMTU('65535')).toBe(65535);
		expect(parseMTU('')).toBe(0);
	});

	test('whitespace and blank lines are trimmed and leave the snapshot unchanged', () => {
		const draft = tunDraftFrom({ name: 'a', rules: ['tcp'] });
		const messy = { ...draft, name: ' a ', rules: '\n tcp \n\n' };
		expect(tunSnapshot(messy)).toBe(tunSnapshot(draft));
		expect(readTUN(messy)).toEqual({ ok: true, tun: { name: 'a', rules: ['tcp'] } });
	});

	test('malformed sets are an error, beside a bad MTU', () => {
		expect(readTUN({ ...tunDraftFrom(null), sets: 'office' })).toEqual({
			ok: false,
			errors: { tunSets: 'tproxySetsInvalid' }
		});
		expect(readTUN({ ...tunDraftFrom(null), sets: 'office', mtu: 'x' })).toEqual({
			ok: false,
			errors: { tunMTU: 'tunMTUInvalid', tunSets: 'tproxySetsInvalid' }
		});
	});
});

describe('global TPROXY settings', () => {
	test('every stored setting reads back unchanged', () => {
		for (const tproxy of [
			{},
			{ backend: 'iptables' },
			{
				backend: 'nftables',
				rules: ['udp->53', 'pass->@reserved,@local,@office', 'tcp'],
				sets: { lab: ['198.51.100.0/24'], office: ['10.8.0.0/16', '192.0.2.10'] }
			},
			{ backend: 'windivert', rules: ['tcp->443'] },
			{ fuse: { block: true } }
		] as TPROXY[]) {
			expect(savedTPROXY(tproxy), JSON.stringify(tproxy)).toEqual(tproxy);
		}
	});

	test('nothing stored drafts empty fields and saves an empty object', () => {
		const draft = tproxyDraftFrom(null);
		expect(draft).toEqual({ backend: '', rules: '', sets: '', fuse: { block: false } });
		expect(readTPROXY(draft)).toEqual({ ok: true, tproxy: {} });
	});

	test('sets read one per line as name = networks, and reject anything else', () => {
		expect(parseSets('office = 10.8.0.0/16, 192.0.2.10\n\n lab=198.51.100.0/24 ')).toEqual({
			office: ['10.8.0.0/16', '192.0.2.10'],
			lab: ['198.51.100.0/24']
		});
		expect(parseSets(' ')).toEqual({});
		for (const sets of ['office', '= 10.0.0.0/8', 'office =', 'a = 1.1.1.1\na = 2.2.2.2']) {
			expect(parseSets(sets), sets).toBeNull();
		}
		expect(readTPROXY({ ...tproxyDraftFrom(null), sets: 'office' })).toEqual({
			ok: false,
			errors: { tproxySets: 'tproxySetsInvalid' }
		});
		expect(tproxySnapshot({ ...tproxyDraftFrom(null), sets: 'b = 2.2.2.2\na = 1.1.1.1' })).toBe(
			tproxySnapshot({ ...tproxyDraftFrom(null), sets: 'a=1.1.1.1\nb = 2.2.2.2' })
		);
	});
});

describe('defaults', () => {
	const tunDefaults: TUN = {
		name: 'jumpway',
		addresses: ['198.18.0.1/30', 'fd00:6a77:7761::1/64'],
		mtu: 1500,
		rules: ['pass->@reserved,@local,@no_proxy', 'tcp', 'udp'],
		stack: 'gvisor'
	};

	test('unset TUN fields show their defaults, are unchanged and are not saved', () => {
		const draft = tunDraftFrom({}, tunDefaults);
		expect(draft).toEqual({
			name: 'jumpway',
			addresses: '198.18.0.1/30\nfd00:6a77:7761::1/64',
			mtu: '1500',
			rules: 'pass->@reserved,@local,@no_proxy\ntcp\nudp',
			sets: '',
			strictRoutes: '',
			stack: 'gvisor',
			fuse: { block: false }
		});
		expect(Object.values(tunChanged(draft, tunDefaults)).some(Boolean)).toBe(false);
		expect(readTUN(draft, tunDefaults)).toEqual({ ok: true, tun: {} });
	});

	test('a field differing from its default is changed and saved; typing the default back or clearing it unsets it', () => {
		const draft = { ...tunDraftFrom({}, tunDefaults), mtu: '1400', name: 'jw' };
		expect(tunChanged(draft, tunDefaults)).toEqual({
			name: true,
			addresses: false,
			mtu: true,
			rules: false,
			sets: false,
			strictRoutes: false,
			stack: false,
			fuse: false
		});
		expect(readTUN(draft, tunDefaults)).toEqual({ ok: true, tun: { name: 'jw', mtu: 1400 } });
		for (const mtu of ['1500', ' 1500 ', '']) {
			expect(tunChanged({ ...draft, mtu }, tunDefaults).mtu, mtu).toBe(false);
		}
		expect(readTUN({ ...draft, mtu: '', name: '' }, tunDefaults)).toEqual({ ok: true, tun: {} });
		expect(tunSnapshot({ ...draft, mtu: '' }, tunDefaults)).toBe(
			tunSnapshot({ ...draft, mtu: '1500' }, tunDefaults)
		);
	});

	test('the fuse of either entry has no behavior checked by default, and is saved only with one', () => {
		const tun = tunDraftFrom({}, tunDefaults);
		expect(tunChanged({ ...tun, fuse: { block: true } }, tunDefaults).fuse).toBe(true);
		expect(readTUN({ ...tun, fuse: { block: true } }, tunDefaults)).toEqual({
			ok: true,
			tun: { fuse: { block: true } }
		});
		expect(tunDraftFrom({ fuse: { block: true } }, tunDefaults).fuse).toEqual({ block: true });
		// A fuse with no behavior is one that does nothing.
		expect(tunDraftFrom({ fuse: {} }, tunDefaults).fuse).toEqual({ block: false });
		expect(readTUN({ ...tun, fuse: { block: false } }, tunDefaults)).toEqual({ ok: true, tun: {} });
		expect(tunSnapshot({ ...tun, fuse: { block: true } }, tunDefaults)).not.toBe(
			tunSnapshot(tun, tunDefaults)
		);
		const tproxy = tproxyDraftFrom({});
		expect(tproxyChanged({ ...tproxy, fuse: { block: true } }).fuse).toBe(true);
		expect(readTPROXY({ ...tproxy, fuse: { block: true } })).toEqual({
			ok: true,
			tproxy: { fuse: { block: true } }
		});
		expect(readTPROXY({ ...tproxy, fuse: { block: false } })).toEqual({ ok: true, tproxy: {} });
	});

	test('the stack is saved only when it differs from the default', () => {
		const draft = tunDraftFrom({}, tunDefaults);
		expect(tunChanged({ ...draft, stack: 'mixed' }, tunDefaults).stack).toBe(true);
		expect(readTUN({ ...draft, stack: 'mixed' }, tunDefaults)).toEqual({
			ok: true,
			tun: { stack: 'mixed' }
		});
		expect(readTUN(tunDraftFrom({ stack: 'gvisor' }, tunDefaults), tunDefaults)).toEqual({
			ok: true,
			tun: {}
		});
	});

	test('a stored value equal to its default reads as the default', () => {
		expect(readTUN(tunDraftFrom({ mtu: 1500, name: 'jumpway' }, tunDefaults), tunDefaults)).toEqual(
			{
				ok: true,
				tun: {}
			}
		);
	});

	test('a cleared list falls back to its default, and an edited one is saved whole', () => {
		const draft = tunDraftFrom({}, tunDefaults);
		expect(tunChanged({ ...draft, rules: '' }, tunDefaults).rules).toBe(false);
		expect(readTUN({ ...draft, rules: '' }, tunDefaults)).toEqual({ ok: true, tun: {} });
		const edited = {
			...draft,
			rules: 'pass->@office\n' + draft.rules,
			sets: 'office = 10.0.0.0/8',
			strictRoutes: 'on' as const
		};
		expect(readTUN(edited, tunDefaults)).toEqual({
			ok: true,
			tun: {
				rules: ['pass->@office', ...tunDefaults.rules!],
				sets: { office: ['10.0.0.0/8'] },
				strict_routes: true
			}
		});
	});

	test('the TPROXY rules show the defaults and are saved only when they differ', () => {
		const defaults: TPROXY = { backend: 'iptables', rules: ['udp->53', 'tcp', 'udp'] };
		const draft = tproxyDraftFrom({}, defaults);
		expect(draft).toEqual({
			backend: 'iptables',
			rules: 'udp->53\ntcp\nudp',
			sets: '',
			fuse: { block: false }
		});
		expect(readTPROXY({ ...draft, rules: '' }, defaults)).toEqual({ ok: true, tproxy: {} });
		const rules = 'udp->53\npass->@office\ntcp\nudp';
		expect(tproxyChanged({ ...draft, rules }, defaults).rules).toBe(true);
		expect(readTPROXY({ ...draft, rules, sets: 'office = 10.8.0.0/16' }, defaults)).toEqual({
			ok: true,
			tproxy: {
				rules: ['udp->53', 'pass->@office', 'tcp', 'udp'],
				sets: { office: ['10.8.0.0/16'] }
			}
		});
	});

	test('the TPROXY backend shows the platform default and is saved only when another one is chosen', () => {
		const defaults: TPROXY = { backend: 'iptables' };
		const draft = tproxyDraftFrom(null, defaults);
		expect(draft.backend).toBe('iptables');
		expect(readTPROXY(draft, defaults)).toEqual({ ok: true, tproxy: {} });
		expect(tproxyChanged({ ...draft, backend: 'pf' }, defaults).backend).toBe(true);
		expect(readTPROXY({ ...draft, backend: 'pf' }, defaults)).toEqual({
			ok: true,
			tproxy: { backend: 'pf' }
		});
	});
});
