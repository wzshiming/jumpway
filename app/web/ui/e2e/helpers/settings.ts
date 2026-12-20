import type { Page } from '@playwright/test';
import { expect } from '../fixtures/test.ts';
import type { MockApi } from '../mockApi.ts';

// Locators and checks shared by the settings and Advanced YAML specs.

export const addressForm = (page: Page) => page.getByRole('form', { name: /Web UI|网页界面/ });
export const bypassForm = (page: Page) => page.getByRole('form', { name: /No proxy|不走代理/ });
export const udpForm = (page: Page) => page.getByRole('form', { name: 'UDP', exact: true });
export const ipForm = (page: Page) => page.getByRole('form', { name: 'IP', exact: true });
export const dnsForm = (page: Page) => page.getByRole('form', { name: 'DNS', exact: true });
export const fakeIPForm = (page: Page) => page.getByRole('form', { name: 'Fake IP', exact: true });
export const transparentForm = (page: Page) =>
	page.getByRole('form', { name: 'Transparent proxy', exact: true });
export const tunForm = (page: Page) => page.getByRole('form', { name: 'TUN', exact: true });
export const tproxyForm = (page: Page) => page.getByRole('form', { name: 'TPROXY', exact: true });
// Each settings form is a section with an address of its own; a form is reachable once its
// section is shown. Moving between sections keeps every draft, so this asks nothing.
export const showSection = async (
	page: Page,
	section:
		| 'web-ui'
		| 'ip'
		| 'no-proxy'
		| 'system-proxy'
		| 'udp'
		| 'dns'
		| 'fake-ip'
		| 'transparent-proxy'
		| 'tun'
		| 'tproxy'
		| 'ip-location'
		| 'defaults'
) => {
	await page.evaluate((hash) => (location.hash = hash), '#/settings/' + section);
	await expect(page.locator(`[data-settings-panel="${section}"]`)).toBeVisible();
};
export const yamlForm = (page: Page) => page.getByRole('form', { name: 'Advanced YAML' });
export const unsaved = (root: ReturnType<Page['getByRole']>) =>
	root.getByRole('status').filter({ hasText: /Unsaved changes|未保存的修改/ });
export const notice = (page: Page) => page.getByRole('main').getByRole('alert');
export const toast = (page: Page, text: string) =>
	page.getByRole('status').filter({ hasText: text });
export const warning = (page: Page, text: string) =>
	page.locator('[aria-label="Notifications"]').getByRole('alert').filter({ hasText: text });
export const confirmDialog = (page: Page) => page.locator('dialog[open][data-confirm]');
export const writes = (api: MockApi) => api.writes.map((write) => `${write.method} ${write.path}`);
// Chrome logs its own console line for a 400 the test expects; refused or reset requests are
// reported too.
export const expectedFailure = (entry: string) =>
	entry.startsWith('http 400') ||
	entry.includes('status of 400') ||
	entry.startsWith('requestfailed:') ||
	entry.includes('ERR_CONNECTION_REFUSED') ||
	entry.includes('ERR_CONNECTION_RESET');
