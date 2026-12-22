import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { rulesFixture, snapshotFixture, statusFixture, summaryOf } from '../../e2e/fixtures/api';
import App from '../App.svelte';
import {
	ANYCAST_TARGETS,
	BANDWIDTH_SOURCES,
	DEFAULT_PROVIDERS,
	REGION_TARGETS
} from '../lib/regions';
import { toasts } from '../lib/toast.svelte';

// The latency, bandwidth and exit check pages mounted in jsdom against an in-memory /apis stub.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let hangs: (url: string) => boolean;
let aborted: string[];
let asked: { path: string; body: Record<string, unknown> }[];

const json = (body: unknown) =>
	new Response(JSON.stringify(body), {
		status: 200,
		headers: { 'Content-Type': 'application/json' }
	});

beforeEach(() => {
	vi.useFakeTimers();
	localStorage.clear();
	asked = [];
	aborted = [];
	hangs = () => false;
	vi.stubGlobal(
		'fetch',
		vi.fn(async (url: string, init?: RequestInit) => {
			// A request that never answers, until it is aborted.
			if (hangs(url)) {
				return new Promise<Response>((_, reject) => {
					init!.signal!.addEventListener('abort', () => {
						aborted.push(url);
						reject(new DOMException('aborted', 'AbortError'));
					});
				});
			}
			if (url === '/apis/diagnostics/vias') return json({ rules: ['office'], nodes: ['hk'] });
			if (url === '/apis/diagnostics/bandwidth' || url === '/apis/diagnostics/latency') {
				const body = JSON.parse(String(init?.body)) as Record<string, unknown> & {
					via: { rule?: string };
				};
				asked.push({ path: url, body });
				if (url.endsWith('/latency')) {
					// The regions: Tokyo is near, and Tencent answers nothing.
					if (String(body.url).includes('myqcloud')) {
						return json({ ...body, total: 2, error: 'timeout' });
					}
					const near = /ap-northeast-1|hnd-jp|ap-tokyo/.test(String(body.url));
					return json({ ...body, first_byte: near ? 60 : 150, total: 151, status: 200 });
				}
				const fast = body.via.rule === 'office';
				// By region, Tokyo's file downloads fastest.
				const near = String(body.url ?? '').includes('hnd-jp') ? 20 : 0;
				return json({ ...body, bytes: 50 << 20, seconds: 4, mbps: (fast ? 104.86 : 8.5) + near });
			}
			if (url.startsWith('/apis/diagnostics/')) {
				const body = JSON.parse(String(init?.body)) as Record<string, unknown>;
				asked.push({ path: url, body });
				const via = body.via;
				switch (url) {
					case '/apis/diagnostics/exits':
						return json({
							via,
							sources: [
								{ source: 'cloudflare', region: 'global', ip: '198.51.100.1', country: 'JP' },
								{
									source: 'ipinfo',
									region: 'north-america',
									ip: '198.51.100.1',
									country: 'JP',
									location: 'Tokyo',
									org: 'AS16509 Amazon.com, Inc.'
								},
								{ source: 'yandex', region: 'europe', ip: '198.51.100.1' },
								{ source: 'bilibili', region: 'east-asia', ip: '203.0.113.7' },
								{ source: 'ipip', region: 'east-asia', error: 'answered 403' }
							]
						});
					case '/apis/diagnostics/udp':
						return json({
							via,
							mappings: [
								{ server: 'stun.a:1', mapped: '198.51.100.1:5000', rtt: 40 },
								{ server: 'stun.b:2', mapped: '198.51.100.1:5001', rtt: 41 }
							],
							nat: 'symmetric'
						});
					case '/apis/diagnostics/ip':
						return json({ via, ip: '198.51.100.1', country: 'JP', colo: 'NRT' });
					case '/apis/diagnostics/ipv6':
						return json({ via, ip: '2001:db8::1' });
				}
			}
			if (url === '/apis/configs/status') return json(statusFixture);
			if (url === '/apis/configs/rules') return json(rulesFixture);
			if (url === '/apis/stats') return json(snapshotFixture);
			if (url === '/apis/stats/summary') return json(summaryOf(snapshotFixture));
			return new Response('not found', { status: 404 });
		})
	);
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	toasts.clear();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	document.body.innerHTML = '';
	history.replaceState(null, '', '/');
});

const settle = async (times = 1) => {
	for (let i = 0; i < times; i++) await vi.advanceTimersByTimeAsync(0);
};
const compact = (element: Element | null | undefined) =>
	element?.textContent?.replace(/\s+/g, ' ').trim() ?? null;
const button = (label: string) =>
	Array.from(target.querySelectorAll('button')).find((b) => compact(b) === label)!;

async function render(hash: string) {
	history.replaceState(null, '', '/' + hash);
	target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target });
	flushSync();
	await settle();
}

test('the region test measures every provider in every region through one way, and names the nearest', async () => {
	await render('#/latency');
	expect(target.querySelector('h1')?.textContent).toBe('Latency Test');
	// One way, the first rule unless another is chosen, and a column for each provider chosen.
	expect(target.querySelector<HTMLSelectElement>('[data-regions-way]')!.value).toBe('rule:office');
	const columns = () =>
		Array.from(target.querySelectorAll<HTMLElement>('[data-matrix-column]')).map(
			(th) => th.dataset.matrixColumn
		);
	expect(columns()).toEqual([...DEFAULT_PROVIDERS]);
	button('Test all').click();
	await settle(40);
	// The default providers alone, the anycast edges among them.
	const measured = [...ANYCAST_TARGETS, ...REGION_TARGETS].filter((target) =>
		(DEFAULT_PROVIDERS as readonly string[]).includes(target.provider)
	);
	const probes = asked.filter(({ path }) => path === '/apis/diagnostics/latency');
	expect(probes).toHaveLength(measured.length);
	expect(probes.every(({ body }) => (body.via as { rule?: string }).rule === 'office')).toBe(true);
	// The nearest edge is placed by the exit of the way, asked once.
	expect(asked.length - probes.length).toBe(1);
	const cells = (row: string) =>
		Array.from(target.querySelectorAll<HTMLElement>(`[data-matrix-row="${row}"] td`)).map(compact);
	expect(target.querySelector('[data-matrix-row="anycast"] th p')?.textContent).toBe(
		'Nearest edge (anycast)'
	);
	// AWS, Azure, Google Cloud, Cloudflare, Alibaba Cloud, Tencent Cloud: only the edges have no region.
	expect(cells('anycast')).toEqual(['·', '·', '150ms NRT · JP', '150ms NRT · JP', '·', '·']);
	// Each provider keeps its own cell: Tencent Cloud failed, and no other stands in for it.
	const japan = cells('japan');
	expect(japan[0]).toBe('60ms ap-northeast-1');
	expect(japan[3]).toBe('·');
	expect(japan[5]).toBe('✕');
	expect(
		target.querySelector<HTMLElement>('[data-matrix-row="japan"] td:nth-of-type(6) button')!.title
	).toContain('ap-tokyo: ✕ timeout');
	expect(compact(target.querySelector('[data-matrix-column="aws"] [data-matrix-note]'))).toBe(
		'nearest Tokyo / Osaka, 60 ms'
	);

	// Without AWS and Alibaba Cloud, their columns go, and the choice is kept.
	for (const name of ['AWS', 'Alibaba Cloud']) {
		Array.from(target.querySelectorAll<HTMLLabelElement>('[data-regions-providers] label'))
			.find((label) => compact(label) === name)!
			.querySelector('input')!
			.click();
	}
	flushSync();
	expect(JSON.parse(localStorage.getItem('jumpway.regions.providers')!)).toEqual([
		'azure',
		'gcp',
		'cloudflare',
		'tencent'
	]);
	expect(columns()).toEqual(['azure', 'gcp', 'cloudflare', 'tencent']);

	// Only the areas chosen keep their rows, and only those are measured.
	for (const label of Array.from(
		target.querySelectorAll<HTMLLabelElement>('[data-regions-areas] label')
	)) {
		if (compact(label) !== 'East Asia') label.querySelector('input')!.click();
	}
	flushSync();
	expect(localStorage.getItem('jumpway.regions.areas')).toBe('["east-asia"]');
	expect(
		Array.from(target.querySelectorAll<HTMLElement>('[data-matrix-row]')).map(
			(row) => row.dataset.matrixRow
		)
	).toEqual([
		'anycast',
		'cn-north',
		'cn-east',
		'cn-south',
		'cn-west',
		'hong-kong',
		'taiwan',
		'japan',
		'korea'
	]);
});

test('the bandwidth test moves data to and from the nearest edge, then downloads each provider’s file of each region, through one way, one at a time', async () => {
	await render('#/bandwidth');
	expect(target.querySelector('h1')?.textContent).toBe('Bandwidth Test');
	expect(target.querySelector<HTMLSelectElement>('[data-bandwidth-way]')!.value).toBe(
		'rule:office'
	);
	const columns = () =>
		Array.from(target.querySelectorAll<HTMLElement>('[data-matrix-column]')).map(
			(th) => th.dataset.matrixColumn
		);
	expect(columns()).toEqual(['Cloudflare', 'Vultr', 'Hetzner', 'Selectel']);
	button('Test all').click();
	await settle(200);
	// Cloudflare's nearest both ways, then the first file of each provider in each region, in turn.
	const firsts = new Map<string, string>();
	for (const source of BANDWIDTH_SOURCES) {
		const key = source.region + ' ' + source.provider;
		if (source.region && !firsts.has(key)) firsts.set(key, source.download!);
	}
	const downloads = asked.filter(({ path }) => path === '/apis/diagnostics/bandwidth');
	expect(downloads).toHaveLength(2 + firsts.size);
	expect(
		downloads.slice(0, 3).map(({ body }) => [body.via, body.direction, body.bytes, body.url])
	).toEqual([
		[{ rule: 'office' }, 'download', 50 << 20, undefined],
		[{ rule: 'office' }, 'upload', 10 << 20, undefined],
		[{ rule: 'office' }, 'download', 50 << 20, [...firsts.values()][0]]
	]);
	const cells = (row: string) =>
		Array.from(target.querySelectorAll<HTMLElement>(`[data-matrix-row="${row}"] td`)).map(compact);
	// Cloudflare's nearest data center is named by the exit of the way.
	expect(cells('nearest')).toEqual(['105Mbps NRT · JP', '·', '·', '·']);
	expect(cells('nearest-up')).toEqual(['105Mbps NRT · JP', '·', '·', '·']);
	expect(cells('japan')).toEqual(['·', '125Mbps hnd-jp', '·', '·']);
	expect(compact(target.querySelector('[data-matrix-column="Vultr"] [data-matrix-note]'))).toBe(
		'fastest Tokyo / Osaka, 125 Mbps'
	);

	// Without Hetzner, its column goes, and the choice is kept.
	Array.from(target.querySelectorAll<HTMLLabelElement>('[data-bandwidth-providers] label'))
		.find((label) => compact(label) === 'Hetzner')!
		.querySelector('input')!
		.click();
	flushSync();
	expect(localStorage.getItem('jumpway.bandwidth.providers')).toBe(
		'["Cloudflare","Vultr","Selectel"]'
	);
	expect(columns()).toEqual(['Cloudflare', 'Vultr', 'Selectel']);
});

test('the exit check asks the address services, the address, DNS, UDP and IPv6 through the way alone, none from the browser', async () => {
	await render('#/exits');
	expect(target.querySelector('h1')?.textContent).toBe('Exit Check');
	expect(target.querySelector<HTMLSelectElement>('[data-exits-way]')!.value).toBe('rule:office');
	button('Run test').click();
	await settle(10);
	expect(asked.map(({ path, body }) => [path, body.via])).toEqual([
		['/apis/diagnostics/exits', { rule: 'office' }],
		['/apis/diagnostics/dns', { rule: 'office' }],
		['/apis/diagnostics/ip', { rule: 'office' }],
		['/apis/diagnostics/udp', { rule: 'office' }],
		['/apis/diagnostics/ipv6', { rule: 'office' }]
	]);
	expect(compact(target.querySelector('[data-exits-ip]'))).toContain('198.51.100.1');
	expect(compact(target.querySelector('[data-exits-udp]'))).toContain('198.51.100.1 · stun.a:1');
	expect(compact(target.querySelector('[data-exits-udp]'))).toContain('Symmetric NAT');
	expect(compact(target.querySelector('[data-exits-ipv6]'))).toContain('2001:db8::1');
	expect(compact(target.querySelector('[data-exits-source="ipinfo"]'))).toContain(
		'AS16509 Amazon.com, Inc. data center'
	);
	expect(compact(target.querySelector('[data-exits-source="ipip"]'))).toContain('answered 403');
	// Each service under its region.
	expect(compact(target.querySelector('[data-exits-source="yandex"]'))).toContain('yandex Europe');
	// Only the regions chosen are asked, once some are switched off, and nothing is ever asked directly.
	const europe = Array.from(
		target.querySelectorAll<HTMLInputElement>('[data-exits-regions] input')
	)[7];
	europe.click();
	flushSync();
	expect(target.querySelector('[data-exits-baseline]')).toBeNull();
	asked = [];
	button('Run again').click();
	await settle(10);
	expect(
		asked.filter(({ path }) => path === '/apis/diagnostics/exits').map(({ body }) => body.via)
	).toEqual([{ rule: 'office' }]);
	expect(asked.find(({ path }) => path === '/apis/diagnostics/exits')!.body.regions).toEqual([
		'global',
		'east-asia',
		'southeast-asia',
		'south-west-asia',
		'oceania',
		'north-america',
		'south-america',
		'africa'
	]);
});

test('a test stops at once, its requests with it, and can run again', async () => {
	const latency = '/apis/diagnostics/latency';
	hangs = (url) => url === latency || url === '/apis/diagnostics/bandwidth';
	for (const [hash, count] of [
		['#/latency', 16],
		['#/bandwidth', 1]
	] as const) {
		await render(hash);
		aborted = [];
		button('Test all').click();
		await settle(3);
		expect(button('Test all')).toBeUndefined();
		button('Stop').click();
		await settle(5);
		// Those under way end, and none of the rest starts.
		expect(aborted).toHaveLength(count);
		expect(button('Test all').disabled).toBe(false);
		expect(target.querySelectorAll('[data-matrix-cell="failed"]')).toHaveLength(0);
		unmount(app!);
		app = null;
		target.remove();
	}
});

test('each result of the exit check shows as soon as it is known', async () => {
	hangs = (url) => url === '/apis/diagnostics/exits';
	await render('#/exits');
	button('Run test').click();
	await settle(10);
	expect(compact(target.querySelector('[data-exits-ip]'))).toContain('198.51.100.1');
	const loading = () =>
		target.querySelectorAll('[data-exits-sources] [aria-label="Loading..."]').length;
	expect(loading()).toBe(1);
	button('Stop').click();
	await settle(3);
	expect(loading()).toBe(0);
	expect(compact(target.querySelector('[data-exits-ip]'))).toContain('198.51.100.1');
});
