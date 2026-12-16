import type { Locator, Page } from '@playwright/test';
import type { MockApi } from '../mockApi.ts';

// Locators and helpers shared by the statistics, hosts, targets and connections specs.

export const FIXED_NOW = new Date('2026-09-19T09:00:00Z');

export const heading = (page: Page) => page.getByRole('heading', { level: 1 });
export const ruleRows = (page: Page) => page.locator('article[data-rule]');
export const hostRows = (page: Page) => page.locator('article[data-host]');
// Connections are the same kind of item at every width.
export const connectionRows = (page: Page) => page.locator('article[data-connection]');
export const connectionOrder = (page: Page) =>
	connectionRows(page).evaluateAll((rows) =>
		rows.map((row) => (row as HTMLElement).dataset.connection)
	);
export const confirmDialog = (page: Page) =>
	page.locator('dialog[open][aria-describedby="confirm-message"]');
export const tooltip = (page: Page) => page.locator('#tooltip');
// The values of one band in its reading order: column by column, upload above download
// (pass the `[data-traffic]` element itself).
export const metrics = (band: Locator) => band.locator('[data-metric]');
// The expanded content of an item, located through its toggle's aria-controls.
export const detailsOf = async (page: Page, toggle: Locator) =>
	page.locator('#' + (await toggle.getAttribute('aria-controls')));
export const writes = (api: MockApi) => api.writes.map((write) => `${write.method} ${write.path}`);
export const expected400 = (entry: string) =>
	entry.startsWith('http 400') || entry.includes('status of 400');

// Tooltips hide on scroll; scrolling the target into view first keeps the hover's tooltip.
export async function hover(page: Page, locator: Locator) {
	await locator.scrollIntoViewIfNeeded();
	await page.waitForTimeout(100);
	await locator.hover();
}
