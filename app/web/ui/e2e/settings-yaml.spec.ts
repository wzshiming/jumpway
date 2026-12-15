import type { Page } from '@playwright/test';
import { noProxyFixture, rawFixture } from './fixtures/api.ts';
import { expect, test } from './fixtures/test.ts';
import type { MockApi } from './mockApi.ts';

// Settings (web UI address, no-proxy, UDP, DNS, TUN and TPROXY, saved independently) and Advanced YAML in real Chrome
// against the stateful mock. The preview serves the page from 127.0.0.1:4173, so saving that
// address is not a move while any other port is.

const heading = (page: Page) => page.getByRole('heading', { level: 1 });
const addressForm = (page: Page) => page.getByRole('form', { name: /Web UI|网页界面/ });
const bypassForm = (page: Page) => page.getByRole('form', { name: /No proxy|不走代理/ });
const udpForm = (page: Page) => page.getByRole('form', { name: 'UDP', exact: true });
const ipForm = (page: Page) => page.getByRole('form', { name: 'IP', exact: true });
const dnsForm = (page: Page) => page.getByRole('form', { name: 'DNS', exact: true });
const tunForm = (page: Page) => page.getByRole('form', { name: 'TUN', exact: true });
const tproxyForm = (page: Page) => page.getByRole('form', { name: 'TPROXY', exact: true });
// Each settings form is a section with an address of its own; a form is reachable once its
// section is shown. Moving between sections keeps every draft, so this asks nothing.
const showSection = async (
	page: Page,
	section:
		'web-ui' | 'ip' | 'no-proxy' | 'routing' | 'udp' | 'dns' | 'tun' | 'tproxy' | 'ip-location'
) => {
	await page.evaluate((hash) => (location.hash = hash), '#/settings/' + section);
	await expect(page.locator(`[data-settings-panel="${section}"]`)).toBeVisible();
};
const yamlForm = (page: Page) => page.getByRole('form', { name: 'Advanced YAML' });
const unsaved = (root: ReturnType<Page['getByRole']>) =>
	root.getByRole('status').filter({ hasText: /Unsaved changes|未保存的修改/ });
const notice = (page: Page) => page.getByRole('main').getByRole('alert');
const toast = (page: Page, text: string) => page.getByRole('status').filter({ hasText: text });
const warning = (page: Page, text: string) =>
	page.locator('[aria-label="Notifications"]').getByRole('alert').filter({ hasText: text });
const confirmDialog = (page: Page) =>
	page.locator('dialog[open][aria-describedby="confirm-message"]');
const writes = (api: MockApi) => api.writes.map((write) => `${write.method} ${write.path}`);
// Chrome logs its own console line for a 400 the test expects; refused or reset requests are
// reported too.
const expectedFailure = (entry: string) =>
	entry.startsWith('http 400') ||
	entry.includes('status of 400') ||
	entry.startsWith('requestfailed:') ||
	entry.includes('ERR_CONNECTION_REFUSED') ||
	entry.includes('ERR_CONNECTION_RESET');

test('save areas share their button style and only the writing form shows a spinner', async ({
	page,
	api
}) => {
	for (const width of [1280, 375]) {
		await page.setViewportSize({ width, height: 812 });
		let reference: unknown;
		for (const [route, count, sticky] of [
			['rules/office', 1, true],
			['yaml', 1, true],
			['settings', 9, false]
		] as const) {
			await page.goto(`/?width=${width}#/${route}`);
			const bars = page.locator('main [data-form-actions]');
			await expect(bars).toHaveCount(count);
			for (const bar of await bars.all()) {
				const tab = await bar.evaluate(
					(element) =>
						element.closest('[data-settings-panel]')?.getAttribute('data-settings-panel') ?? null
				);
				if (tab) await page.evaluate((hash) => (location.hash = hash), '#/settings/' + tab);
				const save = bar.getByRole('button', { name: 'Save & Apply', exact: true });
				await save.scrollIntoViewIfNeeded();
				await expect(save).toBeVisible();
				await expect(save).toHaveAttribute('type', 'submit');
				await expect(save.locator('svg')).toHaveCount(1);
				const appearance = await save.evaluate((button) => {
					const style = getComputedStyle(button);
					return {
						height: button.getBoundingClientRect().height,
						background: style.backgroundColor,
						color: style.color,
						font: style.font,
						padding: style.padding,
						border: style.border,
						gap: style.gap
					};
				});
				if (!reference) reference = appearance;
				expect(appearance).toEqual(reference);
				expect(await bar.evaluate((element) => getComputedStyle(element).position)).toBe(
					sticky ? 'sticky' : 'static'
				);
				expect(
					await bar
						.locator('button:not([type="submit"])')
						.evaluateAll((buttons) =>
							buttons.every((button) => button.getAttribute('type') === 'button')
						)
				).toBe(true);
			}
			expect(
				await page.locator('main').evaluate((element) => element.scrollWidth <= element.clientWidth)
			).toBe(true);
		}
	}

	await showSection(page, 'no-proxy');
	await bypassForm(page).getByLabel('Hosts / CIDRs', { exact: true }).fill('example.test');
	let release!: () => void;
	api.delay.set(
		'PUT /apis/configs/no-proxy',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	const save = bypassForm(page).getByRole('button', { name: 'Save & Apply', exact: true });
	const before = (await save.boundingBox())!.width;
	await save.click();
	await expect(save).toBeDisabled();
	await expect(save).toHaveAttribute('aria-busy', 'true');
	await expect(save.locator('[data-spinner]')).toHaveCount(1);
	// The forms of the other tabs wait too, without a spinner of their own.
	const hiddenAddress = page.locator('form[aria-labelledby="web-ui-heading"]');
	await expect(hiddenAddress.locator('button[type="submit"]')).toBeDisabled();
	await expect(hiddenAddress.locator('[data-spinner]')).toHaveCount(0);
	expect((await save.boundingBox())!.width).toBe(before);
	release();
	await expect(save).toBeEnabled();
	await expect(save.locator('[data-spinner]')).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/no-proxy']);
});

test('sticky save areas end at the scroller edge and hide whatever scrolls beneath them', async ({
	page
}) => {
	// The page-enter animation still moves the form for 180 ms after load; reduced motion removes it.
	await page.emulateMedia({ reducedMotion: 'reduce' });
	const scrollTo = async (fraction: number) => {
		await page.evaluate((part) => {
			const main = document.getElementById('main')!;
			main.scrollTop = Math.round((main.scrollHeight - main.clientHeight) * part);
		}, fraction);
		await page.evaluate(() => new Promise(requestAnimationFrame));
	};
	await page.goto('/');
	for (const theme of ['light', 'dark'] as const) {
		await page.evaluate((value) => localStorage.setItem('jumpway.theme', value), theme);
		for (const viewport of [
			{ width: 1280, height: 800 },
			{ width: 375, height: 812 }
		]) {
			await page.setViewportSize(viewport);
			for (const route of ['rules/office', 'yaml'] as const) {
				const label = `${route} ${viewport.width}x${viewport.height} ${theme}`;
				await page.goto(`/?t=${theme}&w=${viewport.width}&r=${route}#/${route}`);
				await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
				const bar = page.locator('main [data-form-actions]');
				await expect(bar.getByRole('button', { name: 'Save & Apply', exact: true })).toBeVisible();
				// A YAML editor dragged taller than the viewport makes that page scroll as well.
				if (route === 'yaml')
					await page.locator('#yaml-source').evaluate((textarea) => {
						textarea.style.height = '1600px';
					});
				await scrollTo(0.5);
				const geometry = await page.evaluate(() => {
					const main = document.getElementById('main')!;
					const bar = document.querySelector('main [data-form-actions]')!;
					const m = main.getBoundingClientRect();
					const b = bar.getBoundingClientRect();
					const xs = [b.left + 2, (b.left + b.right) / 2, b.right - 2];
					const uncovered: string[] = [];
					for (let y = Math.ceil(b.top) + 1; y < Math.floor(m.bottom); y += 2) {
						for (const x of xs) {
							const hit = document.elementFromPoint(x, y);
							if (!hit?.closest('[data-form-actions]'))
								uncovered.push(`${Math.round(x)},${y}:${hit?.tagName.toLowerCase()}`);
						}
					}
					// Whole pixels inside the bar's edges, so no row straddles its border and the content above.
					const top = Math.ceil(b.top) + 1;
					const left = Math.ceil(b.left) + 1;
					return {
						scrollTop: main.scrollTop,
						scrollable: main.scrollHeight > main.clientHeight,
						barBottom: b.bottom,
						mainBottom: m.bottom,
						background: getComputedStyle(bar).backgroundColor,
						clip: {
							x: left,
							y: top,
							width: Math.floor(b.right) - left - 1,
							height: Math.floor(m.bottom) - top
						},
						uncovered: uncovered.slice(0, 6),
						uncoveredCount: uncovered.length
					};
				});
				expect(geometry.scrollable, label).toBe(true);
				expect(geometry.scrollTop, label).toBeGreaterThan(0);
				expect(geometry.barBottom, label).toBeCloseTo(geometry.mainBottom, 0);
				expect(geometry.uncovered, `${label}: ${geometry.uncoveredCount} points`).toEqual([]);
				expect(geometry.background, label).toMatch(/^rgb\(/);

				// Pixels from the bar's top down to the scroller's edge must not change when everything
				// underneath is painted magenta; the strip right above the bar proves the paint landed.
				const control = { ...geometry.clip, y: geometry.clip.y - 14, height: 10 };
				const plain = await page.screenshot({ clip: geometry.clip, animations: 'disabled' });
				const plainControl = await page.screenshot({ clip: control, animations: 'disabled' });
				const sentinel = await page.addStyleTag({
					content:
						'main form > :not([data-form-actions]), main form > :not([data-form-actions]) * { background: #ff00ff !important; color: #ff00ff !important; border-color: #ff00ff !important; }'
				});
				const painted = await page.screenshot({ clip: geometry.clip, animations: 'disabled' });
				const paintedControl = await page.screenshot({ clip: control, animations: 'disabled' });
				await sentinel.evaluate((node) => node.parentNode?.removeChild(node));
				expect(plainControl.equals(paintedControl), `${label}: sentinel not painted`).toBe(false);
				expect(plain.equals(painted), `${label}: content shows through the save area`).toBe(true);
				const shot = test
					.info()
					.outputPath(`${route.replace(/\W+/g, '-')}-${viewport.width}-${theme}.png`);
				await page.screenshot({ path: shot, animations: 'disabled' });

				// At the end of the page the bar sits in normal flow: nothing under it, padding kept.
				await scrollTo(1);
				const tail = await page.evaluate(() => {
					const main = document.getElementById('main')!;
					const bar = document.querySelector('main [data-form-actions]')!;
					const b = bar.getBoundingClientRect();
					const previous = bar.previousElementSibling!.getBoundingClientRect();
					return {
						gap: main.getBoundingClientRect().bottom - b.bottom,
						overlap: previous.bottom - b.top
					};
				});
				expect(tail.overlap, label).toBeLessThan(1);
				expect(tail.gap, label).toBeGreaterThanOrEqual(16);
			}
		}
	}
});

test('#/settings: each form keeps its own draft; no-proxy lines are cleaned; a bad port never reaches the API', async ({
	page,
	api
}) => {
	await page.goto('/#/settings');
	await expect(heading(page)).toHaveText('Web UI');
	await expect(page).toHaveTitle('Web UI · JumpWay');
	const host = addressForm(page).getByLabel('Host', { exact: true });
	const port = addressForm(page).getByLabel('Port', { exact: true });
	const list = bypassForm(page).getByLabel('Hosts / CIDRs', { exact: true });
	await expect(host).toHaveValue('127.0.0.1');
	await expect(port).toHaveValue('1088');
	await showSection(page, 'no-proxy');
	await expect(list).toHaveValue(noProxyFixture.list!.join('\n'));
	await expect(
		bypassForm(page).getByLabel('From environment variables', { exact: true })
	).toHaveValue('NO_PROXY\nno_proxy');
	await expect(bypassForm(page).getByLabel('From files or URLs', { exact: true })).toHaveValue('');
	await showSection(page, 'web-ui');
	await expect(unsaved(addressForm(page))).toHaveCount(0);
	await expect(unsaved(bypassForm(page))).toHaveCount(0);

	await port.fill('70000');
	await addressForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(port).toBeFocused();
	await expect(
		addressForm(page).getByText('Port must be a whole number between 0 and 65535.')
	).toBeVisible();
	expect(api.writes).toEqual([]);

	// The preview's own port: a save that is not a move.
	await port.fill('4173');
	await expect(unsaved(addressForm(page))).toBeVisible();
	await expect(unsaved(bypassForm(page))).toHaveCount(0);
	await showSection(page, 'no-proxy');
	await list.fill(' example.test \n\n10.0.0.0/8\n');
	await expect(unsaved(bypassForm(page))).toBeVisible();

	await bypassForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(bypassForm(page))).toHaveCount(0);
	expect(api.writes).toEqual([
		{
			method: 'PUT',
			path: '/apis/configs/no-proxy',
			body: {
				list: ['example.test', '10.0.0.0/8'],
				from_env: ['NO_PROXY', 'no_proxy'],
				from_file: []
			}
		}
	]);
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
	await expect(list).toHaveValue(' example.test \n\n10.0.0.0/8\n');
	await showSection(page, 'web-ui');
	await expect(unsaved(addressForm(page))).toBeVisible();
	await expect(port).toHaveValue('4173');

	await port.focus();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(addressForm(page))).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/no-proxy', 'PUT /apis/configs/web-ui']);
	expect(api.writes[1].body).toEqual({ host: '127.0.0.1', port: 4173 });
	await expect(notice(page)).toHaveCount(0);
	expect(api.requests.filter((entry) => entry === 'GET /apis/configs/web-ui')).toHaveLength(1);
});

test('#/settings/ip-location: IP location picks databases and an update interval, and the choice is saved', async ({
	page,
	api
}) => {
	await page.goto('/#/settings/ip-location');
	const form = page.getByRole('form', { name: 'IP location' });
	await expect(form.getByLabel('Country database', { exact: true })).toHaveValue(
		'sapics-geolite2-country'
	);
	await expect(form.getByLabel('AS database', { exact: true })).toHaveValue('sapics-origin-asn');
	await expect(form.getByLabel('Update interval', { exact: true })).toHaveValue('');
	await expect(form.locator('[data-cache-dir]')).toHaveText(
		'Stored in /home/alice/.jumpway/cache/iplocation'
	);

	await expect(form.getByRole('status')).toHaveText('Databases ready');
	api.geoDatabase = { state: 'failed', error: 'Get "https://github.com/…": connection reset' };
	await expect(form.getByRole('status')).toHaveText(
		'The databases could not be read: Get "https://github.com/…": connection reset'
	);

	// Both directions of name resolution are on by default; that includes the proxy servers.
	const resolve = form.getByRole('switch', {
		name: 'Resolve domain names to IPs, and IPs to domain names, on this machine'
	});
	const proxies = form.getByRole('switch', { name: 'Resolve the domain names of proxy servers' });
	await expect(resolve).toBeChecked();
	await expect(resolve).toHaveAccessibleDescription(/not through the proxies/);
	await expect(proxies).toBeChecked();
	await expect(proxies).toBeDisabled();
	await expect(proxies).toHaveAccessibleDescription('Included in resolving all domain names.');
	await resolve.uncheck();
	await expect(proxies).toBeEnabled();
	await expect(proxies).toBeChecked();
	await proxies.uncheck();
	await form.getByLabel('AS database', { exact: true }).selectOption('iptoasn-ip2asn-asn');
	await form.getByLabel('Update interval', { exact: true }).selectOption({ label: 'Weekly' });
	// Only proxy rules can carry the download; fixed-target forwards are not offered.
	const download = form.getByLabel('Download databases through', { exact: true });
	await expect(download).toHaveValue('');
	await expect(download).toHaveAccessibleDescription(/forward way carries the download/);
	const offered = await download.locator('option').allTextContents();
	expect(offered[0]).toBe('Direct (honors HTTP(S)_PROXY)');
	expect(offered).toContain('Rule office');
	for (const forward of ['mirror', 'db-tunnel', 'lan-entry', 'orphan'])
		expect(offered).not.toContain('Rule ' + forward);
	await download.selectOption({ label: 'Rule office' });
	await expect(unsaved(form)).toBeVisible();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.ipLocation).toEqual({
		asn_source: 'iptoasn-ip2asn-asn',
		update_interval: '168h',
		download_rule: 'office',
		resolve_proxy_hosts: false,
		resolve_domains: false
	});

	await form.getByRole('switch', { name: 'Show where public IP addresses are' }).uncheck();
	await expect(form.getByLabel('Country database', { exact: true })).toBeDisabled();
	await expect(resolve).toBeDisabled();
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.ipLocation).toEqual({
		disabled: true,
		asn_source: 'iptoasn-ip2asn-asn',
		update_interval: '168h',
		download_rule: 'office',
		resolve_proxy_hosts: false,
		resolve_domains: false
	});
	expect(writes(api)).toEqual(['PUT /apis/configs/ip-location', 'PUT /apis/configs/ip-location']);
});

test('a new port shows a persistent moved link with ?lang= and the hash; the closed listener does not replace it', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	api.stopOnMove = true;
	await page.goto('/?lang=zh#/settings');
	await expect(heading(page)).toHaveText('Web UI');
	await addressForm(page).getByLabel('端口', { exact: true }).fill('1099');
	await addressForm(page).getByRole('button', { name: '保存并应用' }).click();
	await expect(notice(page)).toContainText('网页界面已移至');
	const link = notice(page).getByRole('link', { name: '127.0.0.1:1099' });
	await expect(link).toHaveAttribute('href', 'http://127.0.0.1:1099/?lang=zh#/settings');
	await expect(unsaved(addressForm(page))).toHaveCount(0);
	await expect(toast(page, '已保存并应用。')).toBeVisible();
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/web-ui', body: { host: '127.0.0.1', port: 1099 } }
	]);
	// The status refresh after the write was refused, yet no generic banner replaces the notice.
	expect(
		api.requests.filter((entry) => entry === 'GET /apis/configs/status').length
	).toBeGreaterThanOrEqual(2);
	await expect(page.getByRole('main')).not.toContainText('无法连接到 JumpWay。');
	await expect(page.locator('aside [data-state="unknown"]')).toBeVisible();

	await page
		.getByRole('navigation', { name: '导航' })
		.getByRole('link', { name: '配置文件' })
		.click();
	await expect(heading(page)).toHaveText('配置文件');
	await expect(link).toHaveAttribute('href', 'http://127.0.0.1:1099/?lang=zh#/settings');
});

test('port 0 links to the address the status reports', async ({ page, api }) => {
	await page.goto('/#/settings');
	await addressForm(page).getByLabel('Port', { exact: true }).fill('0');
	await addressForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(notice(page)).toContainText('The web UI has moved to');
	await expect(notice(page).getByRole('link', { name: '127.0.0.1:43210' })).toHaveAttribute(
		'href',
		'http://127.0.0.1:43210/#/settings'
	);
	expect(api.status.address).toBe('127.0.0.1:43210');
});

test('port 0 with the old listener gone says only that the address changed', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	api.stopOnMove = true;
	await page.goto('/#/settings');
	await addressForm(page).getByLabel('Port', { exact: true }).fill('0');
	await addressForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
	await expect(notice(page)).toHaveText(
		'Saved. The listen address changed. Open the address shown in the tray status item.'
	);
	await expect(notice(page).getByRole('link')).toHaveCount(0);
	await expect(page.getByRole('main')).not.toContainText('Cannot reach JumpWay.');
});

test('a port whose bind fails is saved but not moved: the candidate stays unconfirmed until the status reports it running', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	api.bindFails = true;
	await page.goto('/#/settings');
	await addressForm(page).getByLabel('Port', { exact: true }).fill('1099');
	await addressForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(
		warning(page, 'saved, but web_ui: listen tcp 127.0.0.1:1099: bind: address already in use')
	).toBeVisible();
	await expect(notice(page)).toContainText('Saved, but the web UI is not confirmed running.');
	await expect(notice(page)).toContainText('Not confirmed: 127.0.0.1:1099');
	await expect(notice(page)).not.toContainText('has moved to');
	await expect(notice(page).getByRole('link', { name: '127.0.0.1:1099' })).toHaveAttribute(
		'href',
		'http://127.0.0.1:1099/#/settings'
	);
	await expect(unsaved(addressForm(page))).toHaveCount(0);
	await expect(toast(page, 'Saved and applied.')).toHaveCount(0);
	await expect(page.getByRole('main')).not.toContainText('Cannot reach JumpWay.');
	expect(api.status).toMatchObject({ address: '127.0.0.1:1099', running: false });

	// Fixed from the tray: the next poll reports the web UI running there.
	api.status.running = true;
	await expect(notice(page)).toContainText('The web UI has moved to', { timeout: 15_000 });
	await expect(notice(page)).not.toContainText('Not confirmed');
	await expect(notice(page).getByRole('link', { name: '127.0.0.1:1099' })).toHaveAttribute(
		'href',
		'http://127.0.0.1:1099/#/settings'
	);
});

test('no-proxy: a 400 keeps the draft; "saved, but" persists with a warning; a refused write is never reported saved', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	await page.goto('/#/settings');
	await showSection(page, 'no-proxy');
	const list = bypassForm(page).getByLabel('Hosts / CIDRs', { exact: true });
	await expect(list).toHaveValue(noProxyFixture.list!.join('\n'));
	api.fail.set('PUT /apis/configs/no-proxy', 'no_proxy.list[0] "bad host" is not a host or CIDR');
	await list.fill('bad host');
	await bypassForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(bypassForm(page).getByRole('alert')).toContainText(
		'"bad host" is not a host or CIDR'
	);
	await expect(unsaved(bypassForm(page))).toBeVisible();
	await expect(list).toHaveValue('bad host');
	await expect(toast(page, 'Saved and applied.')).toHaveCount(0);

	api.fail.set('PUT /apis/configs/no-proxy', 'saved, but reload failed: dns lookup timed out');
	await bypassForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(bypassForm(page))).toHaveCount(0);
	await expect(bypassForm(page).getByRole('alert')).toHaveCount(0);
	await expect(warning(page, 'saved, but reload failed: dns lookup timed out')).toBeVisible();
	expect(api.noProxy.list).toEqual(['bad host']);

	api.fail.clear();
	api.down.add('/apis/configs/no-proxy');
	await bypassForm(page)
		.getByLabel('From files or URLs', { exact: true })
		.fill('/etc/no_proxy.txt');
	await bypassForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(bypassForm(page).getByRole('alert')).toContainText(
		'The request did not complete. The change may or may not have been applied.'
	);
	await expect(unsaved(bypassForm(page))).toBeVisible();
	await expect(toast(page, 'Saved and applied.')).toHaveCount(0);
	// The refused attempt reached the mock but never became a write.
	expect(api.requests.filter((entry) => entry === 'PUT /apis/configs/no-proxy')).toHaveLength(3);
	expect(writes(api)).toHaveLength(2);
});

test('UDP: the defaults load filled in and are explained; edits are tracked and saved alone; an invalid idle is marked and focused, nothing is sent until fixed', async ({
	page,
	api
}) => {
	await page.goto('/#/settings');
	await showSection(page, 'udp');
	const form = udpForm(page);
	const mode = form.getByLabel('UDP mode', { exact: true });
	const nat = form.getByLabel('UDP NAT', { exact: true });
	const idle = form.getByLabel('UDP idle timeout (s)', { exact: true });
	await expect(mode.locator('option:checked')).toHaveText('Default');
	await expect(mode.locator('option')).toHaveText([
		'Default',
		'Through the exit chain',
		'Direct',
		'Block'
	]);
	await expect(nat.locator('option:checked')).toHaveText('Automatic');
	await expect(nat.locator('option')).toHaveText(['Automatic', 'Full cone', 'Symmetric']);
	await expect(idle).toHaveValue('60');
	await expect(form.locator('[data-reset]')).toHaveCount(0);
	await expect(form).toHaveAccessibleDescription(
		"For the UDP the TUN and TPROXY entries capture, whichever rule carries them, and, once a mode is set, every rule's SOCKS5 UDP ASSOCIATE."
	);
	// The explanations sit in tooltips beside the labels, not as text under the controls.
	await expect(mode).toHaveAccessibleDescription('');
	// Tooltips hide on scroll; scrolling the button into view first keeps the hover's tooltip.
	const help = form.getByRole('button', { name: 'About UDP mode' });
	await help.scrollIntoViewIfNeeded();
	await help.hover();
	await expect(page.locator('#tooltip')).toContainText('Block: dropped');
	await expect(page.locator('#tooltip')).toContainText('not through the exit chain');
	await expect(page.locator('#tooltip')).toContainText('follow the DNS settings');
	await expect(unsaved(form)).toHaveCount(0);

	// Keyboard order follows the layout; each label's help button sits just before its control.
	await mode.focus();
	for (const next of [nat, idle]) {
		await page.keyboard.press('Tab');
		await expect(page.locator(':focus')).toHaveAttribute('data-help', '');
		await page.keyboard.press('Tab');
		await expect(next).toBeFocused();
	}

	await mode.selectOption('block');
	await expect(unsaved(form)).toBeVisible();
	await expect(unsaved(dnsForm(page))).toHaveCount(0);
	await mode.selectOption('');
	await expect(unsaved(form)).toHaveCount(0);

	await mode.selectOption('proxy');
	await nat.selectOption('full-cone');
	await idle.fill('1.5');
	await mode.focus();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(idle).toBeFocused();
	await expect(idle).toHaveAttribute('aria-invalid', 'true');
	await expect(form.locator('#udp-idle-error')).toHaveText(
		'Enter a whole number of seconds from 0 to 4294967295.'
	);
	expect(api.writes).toEqual([]);

	await idle.fill(' 90 ');
	await expect(form.locator('#udp-idle-error')).toHaveCount(0);
	await expect(form.locator('[data-reset]')).toHaveText(['Reset', 'Reset', 'Reset']);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.writes).toEqual([
		{
			method: 'PUT',
			path: '/apis/configs/udp',
			body: { mode: 'proxy', nat: 'full-cone', idle: 90 }
		}
	]);
	expect(api.udp).toEqual({ mode: 'proxy', nat: 'full-cone', idle: 90 });
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
});

test('UDP: stored settings load and resetting them sends an empty object; the form speaks Chinese', async ({
	page,
	api
}) => {
	api.udp = { mode: 'direct', nat: 'symmetric', idle: 120 };
	await page.goto('/#/settings');
	await showSection(page, 'udp');
	const form = udpForm(page);
	await expect(form.getByLabel('UDP mode', { exact: true })).toHaveValue('direct');
	await expect(form.getByLabel('UDP NAT', { exact: true })).toHaveValue('symmetric');
	await expect(form.getByLabel('UDP idle timeout (s)', { exact: true })).toHaveValue('120');
	for (const label of ['UDP mode', 'UDP NAT', 'UDP idle timeout (s)']) {
		await form.getByRole('button', { name: `Reset ${label} to its default` }).click();
		await expect(form.getByLabel(label, { exact: true })).toBeFocused();
	}
	await expect(form.getByLabel('UDP idle timeout (s)', { exact: true })).toHaveValue('60');
	await expect(form.locator('[data-reset]')).toHaveCount(0);
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.udp).toEqual({});

	await page.goto('/?lang=zh#/settings');
	await showSection(page, 'udp');
	const zh = page.getByRole('form', { name: 'UDP', exact: true });
	await expect(zh.getByLabel('UDP 模式', { exact: true }).locator('option:checked')).toHaveText(
		'默认'
	);
	await expect(zh.getByLabel('UDP NAT 类型', { exact: true }).locator('option:checked')).toHaveText(
		'自动'
	);
	await expect(zh.getByLabel('UDP 空闲超时（秒）', { exact: true })).toHaveValue('60');
	await zh.getByLabel('UDP 空闲超时（秒）', { exact: true }).fill('30');
	await expect(zh.getByRole('button', { name: '将UDP 空闲超时（秒）恢复为默认值' })).toHaveText(
		'重置'
	);
});

test('DNS: the defaults load filled in and are explained; edits are tracked and saved alone; an invalid server or idle is marked and focused, nothing is sent until fixed', async ({
	page,
	api
}) => {
	await page.goto('/#/settings');
	await showSection(page, 'dns');
	const form = dnsForm(page);
	const servers = form.getByLabel('DNS servers', { exact: true });
	const via = form.getByLabel('Ask through', { exact: true });
	const idle = form.getByLabel('DNS timeout (s)', { exact: true });
	await expect(servers).toHaveValue('');
	await expect(servers).toHaveAttribute('placeholder', 'Server the query was sent to, over TCP');
	await expect(via.locator('option:checked')).toHaveText('The rule carrying the capture');
	await expect(via.locator('option')).toHaveText([
		'The rule carrying the capture',
		'Direct (from this machine)',
		'Rule office',
		'Rule lab'
	]);
	await expect(idle).toHaveValue('10');
	await expect(form).toHaveAccessibleDescription(
		'For the DNS queries the TUN and TPROXY entries capture, whichever rule carries them.'
	);
	await expect(form.getByRole('button', { name: 'About DNS servers' })).toBeVisible();
	await expect(form.getByRole('button', { name: 'About Ask through' })).toBeVisible();
	await expect(unsaved(form)).toHaveCount(0);

	await idle.fill('5');
	await expect(unsaved(form)).toBeVisible();
	await expect(unsaved(addressForm(page))).toHaveCount(0);
	await expect(unsaved(bypassForm(page))).toHaveCount(0);
	await idle.fill('');
	await expect(unsaved(form)).toHaveCount(0);
	await idle.fill('10');

	// A UDP server is an IP: a name is asked over tcp:// or tls://.
	await servers.fill('tls://dns.google\ndns.example:53');
	await idle.fill('4294967296');
	await via.focus();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(servers).toBeFocused();
	await expect(servers).toHaveAttribute('aria-invalid', 'true');
	await expect(form.locator('#dns-servers-error')).toHaveText(
		'Enter each server on its own line as IP:port, udp://IP[:port], tcp://host[:port] or tls://host[:port], with an optional ?sni=name for TLS.'
	);
	await expect(idle).toHaveAttribute('aria-invalid', 'true');
	await expect(form.locator('#dns-idle-error')).toHaveText(
		'Enter a whole number of seconds from 0 to 4294967295.'
	);
	expect(api.writes).toEqual([]);

	await servers.fill(' tls://1.1.1.1?sni=one.one.one.one \n[2606:4700::1111]:53\n');
	await via.selectOption({ label: 'Rule office' });
	await idle.fill('7');
	await idle.focus();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	const want = {
		servers: ['tls://1.1.1.1?sni=one.one.one.one', '[2606:4700::1111]:53'],
		rule: 'office',
		idle: 7
	};
	expect(api.writes).toEqual([{ method: 'PUT', path: '/apis/configs/dns', body: want }]);
	expect(api.dns).toEqual(want);
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
});

test('IP: the IP families select keeps one family by disabling the other, loads stored flags and speaks Chinese', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	api.ip = { disable_ipv6: true };
	await page.goto('/#/settings');
	await showSection(page, 'ip');
	const form = ipForm(page);
	const family = form.getByLabel('IP families', { exact: true });
	await expect(family.locator('option')).toHaveText([
		'IPv4 and IPv6',
		'IPv4 only (disable IPv6)',
		'IPv6 only (disable IPv4)'
	]);
	await expect(family.locator('option:checked')).toHaveText('IPv4 only (disable IPv6)');
	await expect(form.getByRole('button', { name: 'About IP families' })).toBeVisible();
	await expect(unsaved(form)).toHaveCount(0);

	await family.selectOption('ipv6');
	await expect(unsaved(form)).toBeVisible();
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.ip).toEqual({ disable_ipv4: true });
	expect(writes(api)).toEqual(['PUT /apis/configs/ip']);

	// DNS says it follows the saved IP families, linking back to them; a server of the family left
	// out is refused by the server, not here.
	await showSection(page, 'dns');
	const note = page.locator('[data-settings-panel="dns"] [data-family-note]');
	await expect(note).toHaveText('Only IPv6 is used here, following the IP settings.');
	const dns = dnsForm(page);
	await dns
		.getByLabel('Ask through', { exact: true })
		.selectOption({ label: 'Direct (from this machine)' });
	await dns.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(dns)).toHaveCount(0);
	expect(api.dns).toEqual({ direct: true });
	expect(api.ip).toEqual({ disable_ipv4: true });

	await note.getByRole('link', { name: 'IP settings' }).click();
	await expect(page).toHaveURL(/#\/settings\/ip$/);
	await expect(family).toBeEnabled();
	await family.selectOption('');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.ip).toEqual({});

	await page.goto('/?lang=zh#/settings');
	await showSection(page, 'ip');
	const zh = ipForm(page).getByLabel('IP 协议', { exact: true });
	await expect(zh.locator('option')).toHaveText([
		'IPv4 和 IPv6',
		'仅 IPv4（禁用 IPv6）',
		'仅 IPv6（禁用 IPv4）'
	]);
});

test('DNS: stored settings load, clearing them sends an empty object, a 400 keeps the draft, and the form speaks Chinese', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	// The one server of an earlier configuration was asked over TCP, and shows so.
	api.dns = { server: '1.1.1.1:53', direct: true, idle: 30 };
	await page.goto('/#/settings');
	await showSection(page, 'dns');
	const form = dnsForm(page);
	await expect(form.getByLabel('DNS servers', { exact: true })).toHaveValue('tcp://1.1.1.1:53');
	await expect(form.getByLabel('Ask through', { exact: true })).toHaveValue('direct');
	await expect(form.getByLabel('DNS timeout (s)', { exact: true })).toHaveValue('30');

	api.fail.set('PUT /apis/configs/dns', 'dns.servers[1] "1.1.1.1:5300" is refused');
	await form.getByLabel('DNS servers', { exact: true }).fill('1.1.1.1:53\n1.1.1.1:5300');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(form.getByRole('alert')).toContainText('is refused');
	await expect(unsaved(form)).toBeVisible();
	api.fail.clear();

	await form.getByLabel('DNS servers', { exact: true }).fill('');
	await form.getByLabel('Ask through', { exact: true }).selectOption('');
	await form.getByLabel('DNS timeout (s)', { exact: true }).fill('0');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.dns).toEqual({});

	// The mode udp of an earlier configuration is explained, and kept until a setting changes.
	api.dns = { mode: 'udp' };
	await page.goto('/?lang=zh#/settings');
	await showSection(page, 'dns');
	const zh = dnsForm(page);
	await expect(zh.getByText('JumpWay 不处理 DNS 查询')).toBeVisible();
	await expect(zh.getByLabel('查询方式', { exact: true }).locator('option:checked')).toHaveText(
		'承载捕获的规则'
	);
	await expect(zh.getByLabel('DNS 超时（秒）', { exact: true })).toHaveValue('10');
	await zh.getByLabel('DNS 服务器', { exact: true }).fill('x');
	await expect(zh.getByText('JumpWay 不处理 DNS 查询')).toHaveCount(0);
	await zh.getByRole('button', { name: '保存并应用' }).click();
	await expect(zh.locator('#dns-servers-error')).toHaveText(
		'每行写一个服务器，格式为 IP:port、udp://IP[:port]、tcp://host[:port] 或 tls://host[:port]，TLS 可加 ?sni=名称。'
	);
	await zh.getByLabel('DNS 服务器', { exact: true }).fill('');
	await zh.getByRole('button', { name: '保存并应用' }).click();
	await expect(unsaved(zh)).toHaveCount(0);
	expect(api.dns).toEqual({ mode: 'udp' });
});

test('TUN: the defaults of this machine load filled in; edits are saved alone and can be reset; a bad MTU is marked and focused, nothing is sent until fixed', async ({
	page,
	api
}) => {
	await page.goto('/#/settings');
	await showSection(page, 'tun');
	const form = tunForm(page);
	await expect(form).toHaveAccessibleDescription(/virtual network interface the TUN entry opens/);
	const mtu = form.getByLabel('MTU', { exact: true });
	await expect(form.getByLabel('Interface name', { exact: true })).toHaveValue('jumpway');
	await expect(mtu).toHaveValue('1500');
	await expect(form.getByLabel('Interface addresses', { exact: true })).toHaveValue(
		'198.18.0.1/30\nfd00:6a77:7761::1/64'
	);
	await expect(form.getByLabel('Rules', { exact: true })).toHaveValue(
		'pass->100.64.0.0/10,fd7a:115c:a1e0::/48,@no_proxy\ntcp\nudp'
	);
	await expect(form.getByLabel('Sets', { exact: true })).toHaveValue('');
	await expect(form.getByLabel('Route priority', { exact: true })).toHaveValue('');
	await expect(form.getByLabel('Network stack', { exact: true })).toHaveValue('gvisor');
	await expect(form.locator('[data-reset]')).toHaveCount(0);
	await expect(unsaved(form)).toHaveCount(0);

	await mtu.fill('9');
	await expect(unsaved(form)).toHaveCount(1);
	await expect(unsaved(tproxyForm(page))).toHaveCount(0);
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(mtu).toHaveAttribute('aria-invalid', 'true');
	await expect(mtu).toBeFocused();
	await expect(
		form.getByText('Enter a whole number from 1280 to 65535, or leave it empty.')
	).toBeVisible();
	expect(writes(api)).toEqual([]);

	await mtu.fill('1400');
	await form.getByLabel('Rules', { exact: true }).fill('pass->@office\nreject:quic\ntcp\nudp\n');
	await form.getByLabel('Sets', { exact: true }).fill('office = 10.8.0.0/16');
	await form.getByLabel('Network stack', { exact: true }).selectOption('mixed');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/tun']);
	expect(api.tun).toEqual({
		mtu: 1400,
		rules: ['pass->@office', 'reject:quic', 'tcp', 'udp'],
		sets: { office: ['10.8.0.0/16'] },
		stack: 'mixed'
	});

	// A saved change can be reset as well: the default comes back and is no longer stored.
	const reset = form.getByRole('button', { name: 'Reset MTU to its default' });
	await expect(reset).toHaveText('Reset');
	await reset.click();
	await expect(mtu).toHaveValue('1500');
	await expect(mtu).toBeFocused();
	await expect(reset).toHaveCount(0);
	await expect(unsaved(form)).toBeVisible();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.tun).toEqual({
		rules: ['pass->@office', 'reject:quic', 'tcp', 'udp'],
		sets: { office: ['10.8.0.0/16'] },
		stack: 'mixed'
	});
});

test('TPROXY: stored settings load; the default rules show and a set of the office can be passed; bad sets are refused; the form speaks Chinese', async ({
	page,
	api
}) => {
	api.tproxy = { backend: 'pf', sets: { office: ['10.8.0.0/16'] } };
	await page.goto('/#/settings');
	await showSection(page, 'tproxy');
	const form = tproxyForm(page);
	const rules = form.getByLabel('Rules', { exact: true });
	const sets = form.getByLabel('Sets', { exact: true });
	await expect(form.getByLabel('Backend', { exact: true })).toHaveValue('pf');
	await expect(rules).toHaveValue(
		'udp->53\ntcp->53\npass->@reserved,@local,@no_proxy\npass:udp->67..68,137..138,1900,5353,41641\ntcp\nudp'
	);
	await expect(sets).toHaveValue('office = 10.8.0.0/16');

	await sets.fill('office 10.8.0.0/16');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(sets).toHaveAttribute('aria-invalid', 'true');
	await expect(sets).toBeFocused();
	expect(writes(api)).toEqual([]);

	await sets.fill('office = 10.8.0.0/16');
	await form.getByRole('button', { name: 'Reset Backend to its default' }).click();
	await expect(form.getByLabel('Backend', { exact: true })).toHaveValue('iptables');
	await rules.fill('udp->53\npass->@reserved,@local,@no_proxy,@office\ntcp\nudp');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/tproxy']);
	expect(api.tproxy).toEqual({
		rules: ['udp->53', 'pass->@reserved,@local,@no_proxy,@office', 'tcp', 'udp'],
		sets: { office: ['10.8.0.0/16'] }
	});

	await page.goto('/?lang=zh#/settings');
	await showSection(page, 'tproxy');
	const zh = tproxyForm(page);
	await expect(zh.getByLabel('后端', { exact: true }).locator('option:checked')).toHaveText(
		'iptables（Linux）'
	);
	await expect(zh.getByLabel('规则', { exact: true })).toHaveValue(
		'udp->53\npass->@reserved,@local,@no_proxy,@office\ntcp\nudp'
	);
	await showSection(page, 'tun');
	await expect(tunForm(page).getByLabel('网卡名称', { exact: true })).toHaveValue('jumpway');
});

test('a refused address write keeps the draft and offers the candidate link; the retry lands', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	await page.goto('/#/settings');
	const port = addressForm(page).getByLabel('Port', { exact: true });
	await expect(port).toHaveValue('1088');
	api.down.add('/apis/configs/web-ui');
	await port.fill('1099');
	await addressForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(notice(page)).toContainText(
		'The request did not complete. The change may or may not have been applied.'
	);
	await expect(notice(page)).toContainText('If it was applied, the web UI is now at');
	await expect(notice(page).getByRole('link', { name: '127.0.0.1:1099' })).toHaveAttribute(
		'href',
		'http://127.0.0.1:1099/#/settings'
	);
	await expect(unsaved(addressForm(page))).toBeVisible();
	await expect(port).toHaveValue('1099');
	await expect(toast(page, 'Saved and applied.')).toHaveCount(0);

	api.down.clear();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(notice(page)).toContainText('The web UI has moved to');
	await expect(unsaved(addressForm(page))).toHaveCount(0);
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
	expect(api.requests.filter((entry) => entry === 'PUT /apis/configs/web-ui')).toHaveLength(2);
	expect(writes(api)).toEqual(['PUT /apis/configs/web-ui']);
});

test('a status answer requested before the write cannot dismiss the candidate link, even when it arrives after the lost answer', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	let release!: () => void;
	api.delay.set('GET /apis/configs/status', new Promise<void>((resolve) => (release = resolve)));
	await page.goto('/#/settings');
	const port = addressForm(page).getByLabel('Port', { exact: true });
	await expect(port).toHaveValue('1088');
	await expect(page.locator('aside [data-state="unknown"]')).toBeVisible();
	expect(api.requests.filter((entry) => entry === 'GET /apis/configs/status')).toHaveLength(1);

	// The write lands and closes the old listener, but its answer is lost on the way back.
	api.stopOnMove = true;
	api.lost.add('/apis/configs/web-ui');
	await port.fill('1099');
	await addressForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	const link = notice(page).getByRole('link', { name: '127.0.0.1:1099' });
	await expect(notice(page)).toContainText('If it was applied, the web UI is now at');
	await expect(link).toHaveAttribute('href', 'http://127.0.0.1:1099/#/settings');
	await expect(unsaved(addressForm(page))).toBeVisible();
	expect(api.webUI).toEqual({ host: '127.0.0.1', port: 1099 });

	// The poll that started before the save answers now: it only describes the old listener.
	const answered = page.waitForResponse('**/apis/configs/status');
	release();
	await answered;
	await expect(page.locator('aside [data-state="running"]')).toBeVisible();
	await expect(notice(page)).toContainText('If it was applied, the web UI is now at');
	await expect(link).toHaveAttribute('href', 'http://127.0.0.1:1099/#/settings');
	await expect(toast(page, 'Saved and applied.')).toHaveCount(0);
});

test('port 0 whose bind fails is saved but unconfirmed and never linked as :0', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	api.bindFails = true;
	await page.goto('/#/settings');
	await addressForm(page).getByLabel('Port', { exact: true }).fill('0');
	await addressForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(
		warning(page, 'saved, but web_ui: listen tcp 127.0.0.1:0: bind: address already in use')
	).toBeVisible();
	await expect(notice(page)).toContainText('Saved, but the web UI is not confirmed running.');
	await expect(notice(page)).toContainText('The Web UI may have stopped.');
	await expect(notice(page)).not.toContainText('applied');
	await expect(notice(page).getByRole('link')).toHaveCount(0);
	await expect(page.locator('main a[href*=":0/"]')).toHaveCount(0);
	await expect(unsaved(addressForm(page))).toHaveCount(0);
	expect(api.status).toMatchObject({ address: '127.0.0.1:0', running: false });
});

// The page as a LAN browser sees it: served from an unroutable TEST-NET origin, assets answered
// by the preview and /apis by the mock registered before this route. The listener is a wildcard
// bind, which the backend reports as 127.0.0.1.
const LAN = 'http://192.0.2.20:1088';
async function serveFromLAN(page: Page, api: MockApi) {
	const preview = test.info().project.use.baseURL!;
	await page.route(LAN + '/**', async (route) => {
		const url = new URL(route.request().url());
		if (url.pathname.startsWith('/apis/')) return route.fallback();
		const response = await route.fetch({ url: preview + url.pathname + url.search });
		await route.fulfill({ response });
	});
	api.webUI = { host: '0.0.0.0', port: 1088 };
	api.status.address = '127.0.0.1:1088';
	api.stopOnMove = true;
}

test('from a LAN browser, a YAML save that leaves the wildcard web_ui alone is not a move', async ({
	page,
	api
}) => {
	await serveFromLAN(page, api);
	await page.goto(LAN + '/#/yaml');
	const source = page.getByLabel('Configuration YAML', { exact: true });
	await expect(source).toHaveValue(rawFixture.yaml);
	await source.fill(rawFixture.yaml + '# from the lan\n');
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
	// The re-read only happens once the write is known not to have moved the page.
	await expect
		.poll(() => api.requests.filter((entry) => entry === 'GET /apis/configs/raw').length)
		.toBe(2);
	await expect(notice(page)).toHaveCount(0);
	await expect(unsaved(yamlForm(page))).toHaveCount(0);
	await expect(page.locator('aside [data-state="running"]')).toBeVisible();
});

test('from a LAN browser, a wildcard bind follows the name in the location bar to its new port', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	await serveFromLAN(page, api);
	await page.goto(LAN + '/#/settings');
	await expect(addressForm(page).getByLabel('Host', { exact: true })).toHaveValue('0.0.0.0');
	await addressForm(page).getByLabel('Port', { exact: true }).fill('1099');
	await addressForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(notice(page)).toContainText('The web UI has moved to');
	await expect(notice(page).getByRole('link', { name: '192.0.2.20:1099' })).toHaveAttribute(
		'href',
		'http://192.0.2.20:1099/#/settings'
	);
	expect(api.writes.map((write) => write.body)).toEqual([{ host: '0.0.0.0', port: 1099 }]);
});

test('from a LAN browser, an empty host binds loopback on the same port: a move only the machine itself can follow', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	await serveFromLAN(page, api);
	await page.goto(LAN + '/#/settings');
	const host = addressForm(page).getByLabel('Host', { exact: true });
	await expect(host).toHaveValue('0.0.0.0');
	await host.fill('');
	await addressForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(notice(page)).toContainText('The web UI has moved to');
	await expect(notice(page).getByRole('link', { name: '127.0.0.1:1088' })).toHaveAttribute(
		'href',
		'http://127.0.0.1:1088/#/settings'
	);
	await expect(unsaved(addressForm(page))).toHaveCount(0);
	expect(api.writes.map((write) => write.body)).toEqual([{ host: '', port: 1088 }]);
	await expect(page.locator('aside [data-state="unknown"]')).toBeVisible();
	await expect(page.getByRole('main')).not.toContainText('Cannot reach JumpWay.');
});

// Like a real deployment, the status reports the origin this page is served from; the fixture's
// 127.0.0.1:1088 would otherwise read as a move after every YAML save.
const servedFromHere = (api: MockApi) => {
	api.status.address = '127.0.0.1:4173';
};

test('#/yaml shows the file verbatim; Ctrl+S saves it and re-reads the stored text', async ({
	page,
	api
}) => {
	servedFromHere(api);
	await page.goto('/#/yaml');
	await expect(heading(page)).toHaveText('Config File');
	await expect(page).toHaveTitle('Config File · JumpWay');
	const source = page.getByLabel('Configuration YAML', { exact: true });
	await expect(source).toHaveValue(rawFixture.yaml);
	await expect(source).toHaveAttribute('spellcheck', 'false');
	await expect(unsaved(yamlForm(page))).toHaveCount(0);

	const edited = rawFixture.yaml + '# trailing note\n';
	await source.fill(edited);
	await expect(unsaved(yamlForm(page))).toBeVisible();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(yamlForm(page))).toHaveCount(0);
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/raw', body: { yaml: edited } }
	]);
	expect(api.raw.yaml).toBe(edited);
	await expect(source).toHaveValue(edited);
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
	await expect
		.poll(() => api.requests.filter((entry) => entry === 'GET /apis/configs/raw'))
		.toHaveLength(2);
	await expect(notice(page)).toHaveCount(0);
});

test('YAML reload asks only when dirty; cancel keeps the draft without a request; confirm restores the file', async ({
	page,
	api
}) => {
	await page.goto('/#/yaml');
	const source = page.getByLabel('Configuration YAML', { exact: true });
	await expect(source).toHaveValue(rawFixture.yaml);
	const reads = () => api.requests.filter((entry) => entry === 'GET /apis/configs/raw').length;

	await page.getByRole('button', { name: 'Reload from disk' }).click();
	await expect(toast(page, 'Reloaded from disk.')).toBeVisible();
	await expect(confirmDialog(page)).toHaveCount(0);
	expect(reads()).toBe(2);

	await source.fill('rules: []\n');
	await page.getByRole('button', { name: 'Reload from disk' }).click();
	await expect(confirmDialog(page)).toContainText('Reload from disk and discard unsaved changes?');
	await confirmDialog(page).getByRole('button', { name: 'Cancel' }).click();
	await expect(confirmDialog(page)).toHaveCount(0);
	await expect(source).toHaveValue('rules: []\n');
	await expect(unsaved(yamlForm(page))).toBeVisible();
	expect(reads()).toBe(2);

	await page.getByRole('button', { name: 'Reload from disk' }).click();
	await confirmDialog(page).getByRole('button', { name: 'Reload from disk' }).click();
	await expect(source).toHaveValue(rawFixture.yaml);
	await expect(unsaved(yamlForm(page))).toHaveCount(0);
	expect(reads()).toBe(3);
	expect(api.writes).toEqual([]);
});

test('YAML: a 400 keeps the text dirty; "saved, but" cleans it with a warning; a failed re-read keeps the saved text', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	servedFromHere(api);
	await page.goto('/#/yaml');
	const source = page.getByLabel('Configuration YAML', { exact: true });
	await expect(source).toHaveValue(rawFixture.yaml);

	// The server validates; an empty document is its own 400.
	await source.fill('');
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(yamlForm(page).getByRole('alert')).toContainText('config is empty');
	await expect(unsaved(yamlForm(page))).toBeVisible();

	api.fail.set(
		'PUT /apis/configs/raw',
		'yaml: line 3: mapping values are not allowed in this context'
	);
	await source.fill('web_ui: [\n');
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(yamlForm(page).getByRole('alert')).toContainText(
		'yaml: line 3: mapping values are not allowed in this context'
	);
	await expect(unsaved(yamlForm(page))).toBeVisible();
	await expect(source).toHaveValue('web_ui: [\n');
	await expect(toast(page, 'Saved and applied.')).toHaveCount(0);

	api.fail.set('PUT /apis/configs/raw', 'saved, but reload failed: bind: address already in use');
	api.fail.set('GET /apis/configs/raw', 'store is locked');
	await source.fill('rules: []\n');
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(yamlForm(page))).toHaveCount(0);
	await expect(
		warning(page, 'saved, but reload failed: bind: address already in use')
	).toBeVisible();
	await expect(yamlForm(page).getByRole('alert')).toContainText('store is locked');
	await expect(source).toHaveValue('rules: []\n');
	expect(api.raw.yaml).toBe('rules: []\n');
});

test.describe('screenshots', { tag: '@screenshots' }, () => {
	const shoot = async (page: Page, name: string) => {
		const path = test.info().outputPath(name + '.png');
		await page.screenshot({ path, fullPage: true, animations: 'disabled' });
		test.info().attach(name, { path, contentType: 'image/png' });
		const overflow = await page.evaluate(() => ({
			scrollWidth: document.getElementById('main')!.scrollWidth,
			clientWidth: document.getElementById('main')!.clientWidth
		}));
		expect(overflow.scrollWidth, name).toBeLessThanOrEqual(overflow.clientWidth);
	};

	test('desktop settings in en and YAML in zh', async ({ page }) => {
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.goto('/#/settings');
		await expect(addressForm(page).getByLabel('Port', { exact: true })).toHaveValue('1088');
		await shoot(page, 'desktop-settings-en');
		await page.goto('/?lang=zh#/yaml');
		await expect(page.getByLabel('YAML 配置', { exact: true })).toHaveValue(rawFixture.yaml);
		await shoot(page, 'desktop-yaml-zh');
	});

	test('mobile settings in zh and YAML in en', async ({ page }) => {
		await page.setViewportSize({ width: 375, height: 812 });
		await page.goto('/?lang=zh#/settings');
		await expect(addressForm(page).getByLabel('端口', { exact: true })).toHaveValue('1088');
		await shoot(page, 'mobile-settings-zh');
		await page.goto('/#/yaml');
		await expect(page.getByLabel('Configuration YAML', { exact: true })).toHaveValue(
			rawFixture.yaml
		);
		await shoot(page, 'mobile-yaml-en');
	});
});

test('TUN and TPROXY: with one IP family kept, the previews say the other is refused', async ({
	page,
	api
}) => {
	api.ip = { disable_ipv6: true };
	await page.goto('/#/settings');
	await showSection(page, 'tun');
	const tun = page.getByRole('region', { name: 'Generated routes' });
	await tun.getByRole('button', { name: 'Explain' }).click();
	await expect(tun.locator('[data-explain-family-refused]')).toHaveText(
		'Before any rule, JumpWay refuses every captured IPv6 connection and UDP flow at once, all but DNS (port 53), as the IP settings keep IPv4 alone; DNS answers lose the IPv6 addresses.'
	);
	await showSection(page, 'tproxy');
	const tproxy = page.getByRole('region', { name: 'Generated system rules' });
	await tproxy.getByRole('button', { name: 'Explain' }).click();
	await expect(tproxy.locator('[data-explain-family-refused="ipv4"]')).toContainText(
		'refuses every captured IPv6 connection'
	);
	expect(writes(api)).toEqual([]);
});

test('TUN and TPROXY: the routes and system rules the draft generates are explained without saving it', async ({
	page,
	api,
	failures
}) => {
	failures.allow = (entry) =>
		/http 400: .*\/apis\/configs\/tun\/explain$|status of 400/.test(entry);
	await page.goto('/#/settings');
	await showSection(page, 'tun');
	const tun = page.getByRole('region', { name: 'Generated routes' });
	await tunForm(page).getByLabel('Rules', { exact: true }).fill('pass->@reserved\ntcp\nudp');
	await tun.getByRole('button', { name: 'Explain' }).click();
	await expect(tun.getByRole('heading', { name: '39 routes' })).toBeVisible();
	// The rules JumpWay matches itself, in order, what each does and matches, then what no rule matches.
	const rows = tun.locator('[data-process-rule]');
	await expect(rows).toHaveCount(9);
	await expect(rows.nth(2)).toContainText('office=tcp->@office');
	await expect(rows.nth(2)).toContainText('Through the way');
	await expect(rows.nth(2)).toContainText('To @office');
	await expect(rows.nth(4)).toContainText('Reject');
	await expect(rows.nth(4)).toContainText('UDP · quic');
	await expect(rows.nth(4)).toContainText('Reads the first bytes');
	await expect(rows.nth(5)).toContainText('To *.example.com');
	await expect(rows.last()).toHaveText(/Anything else\s*Direct\s*No rule matches/);
	const sets = tun.locator('[data-process-sets]');
	await expect(sets).toContainText('@office');
	// Each network is an address with its tag, listed with commas.
	await expect(sets.locator('dd').first().locator('[data-match-value]')).toHaveText([
		'10.8.0.0/16',
		'192.0.2.10/32'
	]);
	await expect(sets.locator('dd').first()).toContainText(', ');
	await expect(sets).toContainText('@no_proxy');
	expect(api.explained).toEqual([
		{
			method: 'POST',
			path: '/apis/configs/tun/explain',
			body: { rules: ['pass->@reserved', 'tcp', 'udp'] }
		}
	]);
	expect(writes(api)).toEqual([]);
	await tunForm(page).getByLabel('Rules', { exact: true }).fill('tcp');
	await expect(tun.getByRole('status')).toHaveText(/The settings changed since/);

	await showSection(page, 'tproxy');
	const tproxy = page.getByRole('region', { name: 'Generated system rules' });
	await tproxyForm(page).getByLabel('Backend', { exact: true }).selectOption('nftables');
	await tproxy.getByRole('button', { name: 'Explain' }).click();
	await expect(tproxy.getByText('Backend: nftables')).toBeVisible();
	await expect(tproxy.getByText('Families: IPv4, IPv6')).toBeVisible();
	await expect(tproxy.locator('[data-explain-sockets]')).toContainText(
		'udp socket of the datagrams to port 53 on port 65003'
	);
	// One table, each rule once, the packet filter's step beside JumpWay's, alike for both families:
	// a rule the filter does alike for TCP and UDP is one entry, a rule by domain is JumpWay's alone.
	const rules = tproxy.locator('[data-explain-rule]');
	await expect(rules).toHaveCount(8);
	await expect(tproxy.locator('[data-explain-rules-families]')).toHaveCount(1);
	await expect(tproxy.locator('[data-explain-process]')).toHaveCount(0);
	const ruleNames = await rules.evaluateAll((rows) =>
		rows.map((row) => row.getAttribute('data-explain-rule'))
	);
	expect(ruleNames).toEqual([
		'udp->53',
		'tcp->53',
		'pass->@reserved,@no_proxy,@local',
		'reject:quic',
		'pass:tls->*.example.com',
		'tcp',
		'udp',
		''
	]);
	await expect(rules.nth(0).locator('[data-filter-action]')).toContainText('To JumpWay :65003');
	await expect(rules.nth(0).locator('[data-process-action]')).toHaveText('Through the way');
	await expect(rules.nth(2).locator('[data-filter-action]')).toContainText(/TCP\s+UDP\s+Direct/);
	await expect(rules.nth(2).locator('[data-process-action]')).toHaveText('Direct');
	await expect(rules.nth(4).locator('[data-filter-none]')).toHaveText('Not in the filter');
	await expect(rules.nth(4).locator('[data-process-action]')).toHaveText('Direct');
	// Its narrow networks, single no_proxy addresses and the small reserved blocks, are JumpWay's to pass.
	const narrow = rules.nth(2).locator('[data-system-narrow]');
	await expect(narrow).toContainText('6 narrower networks are passed by JumpWay');
	await expect(narrow.getByText('203.0.113.0/24', { exact: false })).toBeHidden();
	await narrow.locator('summary').click();
	await expect(narrow).toContainText('203.0.113.0/24');
	await expect(rules.nth(3)).toContainText('Matched here by address and port alone');
	await expect(tproxy.locator('[data-family-only]')).toHaveCount(0);
	// The sets are listed once, by family; a set chip shows its networks.
	const systemSets = tproxy.locator('[data-system-sets]');
	await expect(systemSets).toHaveCount(1);
	await expect(tproxy.locator('[data-process-sets]')).toHaveCount(0);
	await expect(systemSets.locator('[data-set-family="IPv4"]').first()).toContainText('10.0.0.0/8');
	await expect(systemSets.locator('[data-set-family="IPv6"]').first()).toContainText('fc00::/7');
	const setChip = rules.nth(2).locator('[data-match-set]').first();
	await setChip.scrollIntoViewIfNeeded();
	await page.waitForTimeout(100);
	await setChip.hover();
	await expect(page.locator('#tooltip')).toContainText('/');
	// The commands are folded, and shown one family at a time.
	const commands = tproxy.locator('[data-explain-commands]');
	await expect(commands.locator('[data-explain-system]').first()).toBeHidden();
	await commands.getByText('Commands the backend runs').click();
	await expect(commands.getByRole('tab', { name: 'IPv4' })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(commands.locator('[data-explain-system]').first()).toContainText(':TPROXY_OUTPUT');
	await expect(commands.getByRole('tabpanel')).toContainText('iptables-restore');
	await commands.getByRole('tab', { name: 'IPv4' }).press('ArrowRight');
	await expect(commands.getByRole('tab', { name: 'IPv6' })).toBeFocused();
	await expect(commands.getByRole('tabpanel')).toContainText('ip6tables-restore');
	expect(writes(api)).toEqual([]);

	api.fail.set(
		'POST /apis/configs/tun/explain',
		'tun.rules: no rule captures or rejects any traffic'
	);
	await showSection(page, 'tun');
	await tun.getByRole('button', { name: 'Explain again' }).click();
	await expect(tun.getByRole('alert')).toHaveText(
		'tun.rules: no rule captures or rejects any traffic'
	);
});
