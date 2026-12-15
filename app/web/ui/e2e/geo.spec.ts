import type { Page } from '@playwright/test';
import { expect, test } from './fixtures/test.ts';
import type { MockApi } from './mockApi.ts';

// Location tags in real Chrome: non-public addresses say what they are, and a domain name shows the
// address it resolved to on the jumpway machine with that address's location.

function locate(api: MockApi) {
	api.geo = {
		'example.com': {
			status: 'found',
			scope: 'public',
			ip: '93.184.215.14',
			resolved: ['93.184.215.14', '2606:2800:21f:cb07:6820:80da:af6b:8b2c'],
			country: 'US',
			asn: 15133,
			org: 'Edgecast'
		},
		'cdn.example.net': {
			status: 'local',
			scope: 'private',
			ip: '10.9.8.7',
			resolved: ['10.9.8.7']
		},
		'127.0.0.1': { status: 'local', scope: 'loopback', ip: '127.0.0.1' },
		'::1': { status: 'local', scope: 'loopback', ip: '::1' },
		'10.1.2.3': { status: 'local', scope: 'private', ip: '10.1.2.3' }
	};
}

const connection = (page: Page, target: string) =>
	page
		.locator('[data-connection]')
		.filter({ has: page.locator(`[data-target]`, { hasText: target }) });

for (const [width, label] of [
	[1280, 'desktop'],
	[375, 'mobile']
] as const) {
	test(`${label}: connections tag loopback and LAN addresses and show where domains resolve`, async ({
		page,
		api
	}) => {
		locate(api);
		await page.setViewportSize({ width, height: 900 });
		await page.goto('/#/connections');

		const web = connection(page, 'example.com:443');
		const resolved = web.locator('[data-geo-scope="public"]');
		await expect(resolved.locator('[data-geo-ip]')).toHaveText('→ 93.184.215.14');
		await expect(resolved).toContainText('US');
		await expect(resolved).toHaveAccessibleName(
			'Resolved on this machine: 93.184.215.14, 2606:2800:21f:cb07:6820:80da:af6b:8b2c · United States · AS15133 Edgecast · a proxy may resolve it differently'
		);
		await expect(web.locator('[data-geo-scope="loopback"]')).toHaveText('Loopback');

		const cdn = connection(page, 'cdn.example.net:443');
		await expect(cdn.locator('[data-geo-scope="private"]')).toHaveText('→ 10.9.8.7 LAN');

		const lan = connection(page, '10.1.2.3:8080');
		await expect(lan.locator('[data-geo-scope="private"]')).toHaveText('LAN');
		// Hovering scrolls the tag into view, and the scroll event hides hover cards: under load it
		// can land after pointerenter, so hover again until the card stays.
		await expect(async () => {
			await page.mouse.move(0, 0);
			await lan.locator('[data-geo-scope="private"]').hover();
			await expect(page.locator('#inspect [data-inspect-scope]')).toHaveText(
				'Private network address (10/8, 172.16/12, 192.168/16, fc00::/7)',
				{ timeout: 1000 }
			);
		}).toPass();

		// A click on a domain name's tag pins its card: every address it resolves to, with their place.
		await page.mouse.move(0, 0);
		await resolved.click();
		const card = page.getByRole('dialog', { name: 'Details: example.com:443' });
		await expect(card.locator('[data-inspect-ip]')).toHaveText([
			'93.184.215.14',
			'2606:2800:21f:cb07:6820:80da:af6b:8b2c'
		]);
		await expect(card).toBeInViewport({ ratio: 1 });
		await page.keyboard.press('Escape');
		await expect(card).toBeHidden();

		const overflow = await page.evaluate(() => {
			const main = document.getElementById('main')!;
			return main.scrollWidth - main.clientWidth;
		});
		expect(overflow).toBeLessThanOrEqual(0);
		for (const tag of await page.locator('main [data-geo-scope]').all()) {
			const [tagBox, itemBox] = await Promise.all([
				tag.boundingBox(),
				tag.locator('xpath=ancestor::article[1]').boundingBox()
			]);
			expect(tagBox!.x + tagBox!.width).toBeLessThanOrEqual(itemBox!.x + itemBox!.width + 1);
		}
		if (process.env.JW_SHOTS)
			await page.screenshot({ path: `${process.env.JW_SHOTS}/geo-${label}.png`, fullPage: true });
	});
}

test('in Chinese the scope tags and the resolution note are translated', async ({ page, api }) => {
	locate(api);
	await page.goto('/?lang=zh#/connections');
	const web = connection(page, 'example.com:443');
	await expect(web.locator('[data-geo-scope="loopback"]')).toHaveText('本机');
	await expect(web.locator('[data-geo-scope="public"]')).toHaveAccessibleName(
		/^本机解析为：93\.184\.215\.14, .* · 美国 · AS15133 Edgecast · 代理出口的解析结果可能不同$/
	);
});

for (const [width, label] of [
	[1280, 'desktop'],
	[375, 'mobile']
] as const) {
	test(`${label}: process sockets tag proxied targets, show the domain name of a public IP, and a failed lookup says why`, async ({
		page,
		api
	}) => {
		api.geo = {
			'198.51.100.53': {
				status: 'found',
				scope: 'public',
				ip: '198.51.100.53',
				names: ['resolver.example.net', 'ns1.example.net'],
				country: 'DE',
				asn: 64500,
				org: 'Example Net'
			},
			'example.com': {
				status: 'found',
				scope: 'public',
				ip: '93.184.215.14',
				resolved: ['93.184.215.14'],
				country: 'US'
			},
			'2001:db8::99': {
				status: 'failed',
				scope: 'public',
				ip: '2001:db8::99',
				error: 'download: connection reset'
			}
		};
		await page.setViewportSize({ width, height: 900 });
		await page.goto('/#/processes');
		await page.getByRole('button', { name: 'Expand: electron-app (5100)' }).click();
		await page.getByRole('button', { name: 'Expand: curl (4242)' }).click();

		// A proxied socket's target is tagged where the proxy took it.
		const proxied = page.locator('[data-socket]', {
			has: page.locator('[data-socket-target]', { hasText: 'example.com:443' })
		});
		await expect(proxied.locator('[data-geo]')).toHaveText('→ 93.184.215.14 🇺🇸 US');

		const named = page
			.locator('[data-socket-addresses]', { hasText: '198.51.100.53:53' })
			.locator('[data-geo]');
		await expect(named.locator('[data-geo-name]')).toHaveText('resolver.example.net +1');
		await expect(named).toContainText('DE');
		await expect(named).toHaveAccessibleName(
			'Domain names: resolver.example.net, ns1.example.net · Germany · AS64500 Example Net'
		);

		const failed = page
			.locator('[data-socket-addresses]', { hasText: '2001:db8::99' })
			.locator('[data-geo]');
		await expect(failed.locator('[data-geo-failed]')).toBeVisible();
		await failed.scrollIntoViewIfNeeded();
		await failed.hover();
		await expect(page.locator('#inspect [data-inspect-status="failed"]')).toHaveText(
			'IP location failed: download: connection reset'
		);
		// The card of an IP address lists the domain names seen resolving to it.
		await page.mouse.move(0, 0);
		await named.click();
		await expect(page.locator('#inspect [data-inspect-names] li')).toHaveText([
			'resolver.example.net',
			'ns1.example.net'
		]);
		await expect(page.locator('#inspect [data-inspect-as]')).toHaveText('AS64500 Example Net');

		const overflow = await page.evaluate(() => {
			const main = document.getElementById('main')!;
			return main.scrollWidth - main.clientWidth;
		});
		expect(overflow).toBeLessThanOrEqual(0);
		if (process.env.JW_SHOTS)
			await page.screenshot({
				path: `${process.env.JW_SHOTS}/geo-names-${label}.png`,
				fullPage: true
			});
	});
}
