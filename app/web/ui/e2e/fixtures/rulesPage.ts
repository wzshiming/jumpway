import type { Locator, Page } from '@playwright/test';
import type { MockApi } from '../mockApi.ts';
import { expectNoDocumentOverflow } from './statsLayout.ts';
import { test } from './test.ts';

// Locators and helpers shared by the rule specs.

// What a legacy proxy rule serves; the editor always spells it out.
export const LEGACY = [{ type: 'http' }, { type: 'socks5' }, { type: 'socks4' }, { type: 'ssh' }];

export const heading = (page: Page) => page.getByRole('heading', { level: 1 });
export const cards = (page: Page) => page.getByRole('main').getByRole('article');
export const cardNames = (page: Page) => cards(page).locator('header a');
export const newRule = (page: Page) =>
	page.getByRole('main').getByRole('link', { name: 'New rule' });
export const form = (page: Page) => page.getByRole('main').locator('form');
export const unsaved = (page: Page) => page.getByRole('main').getByText('Unsaved changes');
export const confirmDialog = (page: Page) => page.locator('dialog[open][data-confirm]');
export const builder = (page: Page) =>
	page.locator('dialog[open][aria-labelledby="url-builder-title"]');
// The route of the rule editor: a map of the ways of the rule, read down, a row a place: above this
// machine the hops the port is opened through, below it the exit chain with its hops and the routes
// that fork it; beside it the panel where what is picked on the map is edited, one at a time.
export const exitEditor = (page: Page) => page.locator('fieldset[aria-labelledby="exit-heading"]');
export const wayMap = (page: Page) => exitEditor(page).locator('[data-way-map]');
export const exitPanel = (page: Page) => exitEditor(page).locator('#exit-panel');
// The hops of the way of the rule itself, in the order connections pass them.
export const exitHops = (page: Page) => wayMap(page).locator('> [data-way-line="exit"] [data-hop]');
// Those the port is opened through, on a remote host, from where the clients connect.
export const listenHops = (page: Page) =>
	wayMap(page).locator('> [data-way-line="listen"] [data-hop]');
// The line of the way of the rule itself, as it reads.
export const exitLine = async (page: Page) =>
	(await wayMap(page).locator('> [data-way-line="exit"]').innerText()).replace(/\s+/g, ' ').trim();
// The URLs of the hop that is being edited.
export const hopUrls = (page: Page) => exitPanel(page).locator('input[id*="-url-"]');
export const chainStages = async (page: Page) =>
	wayMap(page)
		.locator('> .way-line > :not([data-gap])')
		.evaluateAll((rows) => rows.map((row) => row.textContent!.replace(/\s+/g, ' ').trim()));
export const writes = (api: MockApi) => api.writes.map((write) => `${write.method} ${write.path}`);
// Chrome logs its own console line for a 400 the test expects.
export const expected400 = (entry: string) =>
	entry.startsWith('http 400') || entry.includes('status of 400');

// Tooltips hide on scroll; scrolling the target into view first keeps the hover's tooltip.
export async function hover(page: Page, locator: Locator) {
	await locator.scrollIntoViewIfNeeded();
	await page.waitForTimeout(100);
	await locator.hover();
}

// Rejected native traversals are decided by a blocking window.confirm inside popstate.
export function dialogs(page: Page) {
	const seen: string[] = [];
	const control = { accept: false };
	page.on('dialog', (dialog) => {
		seen.push(`${dialog.type()} ${dialog.message()}`);
		void (control.accept ? dialog.accept() : dialog.dismiss());
	});
	return { seen, control };
}

// Full-page screenshot plus a check that nothing in #main runs past the viewport.
export const shoot = async (page: Page, name: string) => {
	const path = test.info().outputPath(name + '.png');
	await page.screenshot({ path, fullPage: true, animations: 'disabled' });
	test.info().attach(name, { path, contentType: 'image/png' });
	await expectNoDocumentOverflow(page, name);
};
