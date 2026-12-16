import type { Page } from '@playwright/test';
import { rawFixture } from './fixtures/api.ts';
import { expect, test } from './fixtures/test.ts';
import {
	addressForm,
	expectedFailure,
	notice,
	toast,
	unsaved,
	warning,
	writes,
	yamlForm
} from './helpers/settings.ts';
import { heading } from './helpers/shell.ts';
import type { MockApi } from './mockApi.ts';

// The web UI address in real Chrome against the stateful mock. The preview serves the page from
// 127.0.0.1:4173, so saving that address is not a move while any other port is.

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
