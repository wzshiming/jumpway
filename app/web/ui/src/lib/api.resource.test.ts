import { afterEach, describe, expect, test, vi } from 'vitest';
import { configsApi } from './api';

type Call = { url: string; method: string; body: unknown };
let calls: Call[];

function stubFetch() {
	calls = [];
	vi.stubGlobal(
		'fetch',
		vi.fn((url: string, init: RequestInit) => {
			calls.push({
				url,
				method: init.method ?? 'GET',
				body: init.body === undefined ? undefined : JSON.parse(String(init.body))
			});
			return Promise.resolve(new Response('null', { status: 200 }));
		})
	);
}

afterEach(() => vi.unstubAllGlobals());

// Each config section is read with GET and written with PUT at one path.
const SECTIONS = [
	['getWebUI', 'updateWebUI', '/apis/configs/web-ui'],
	['getNoProxy', 'updateNoProxy', '/apis/configs/no-proxy'],
	['getIPLocation', 'updateIPLocation', '/apis/configs/ip-location'],
	['getDefaultSettings', 'updateDefaultSettings', '/apis/configs/default-settings'],
	['getUDP', 'updateUDP', '/apis/configs/udp'],
	['getDNS', 'updateDNS', '/apis/configs/dns'],
	['getIP', 'updateIP', '/apis/configs/ip'],
	['getTUN', 'updateTUN', '/apis/configs/tun'],
	['getTPROXY', 'updateTPROXY', '/apis/configs/tproxy'],
	['getRaw', 'updateRaw', '/apis/configs/raw']
] as const;

describe('configsApi sections', () => {
	test.each(SECTIONS)('%s and %s use %s', async (get, update, path) => {
		stubFetch();
		const value = { marker: path };
		await (configsApi[get] as (signal?: AbortSignal) => Promise<unknown>)();
		await (configsApi[update] as (value: unknown, signal?: AbortSignal) => Promise<unknown>)(value);
		expect(calls).toEqual([
			{ url: path, method: 'GET', body: undefined },
			{ url: path, method: 'PUT', body: value }
		]);
	});

	test('an update forwards its abort signal', async () => {
		stubFetch();
		const controller = new AbortController();
		controller.abort();
		await expect(configsApi.updateDNS({} as never, controller.signal)).rejects.toMatchObject({
			kind: 'aborted'
		});
		expect(calls).toEqual([]);
	});

	test('defaults are read only', async () => {
		stubFetch();
		await configsApi.getDefaults();
		expect(calls).toEqual([{ url: '/apis/configs/defaults', method: 'GET', body: undefined }]);
		expect('updateDefaults' in configsApi).toBe(false);
	});
});
