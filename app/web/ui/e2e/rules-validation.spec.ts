import type { Locator } from '@playwright/test';
import {
	exitHops,
	exitPanel,
	heading,
	hopUrls,
	unsaved,
	wayMap,
	writes
} from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';

// Inline validation in the rule editor: names, listen addresses and hop URLs are refused before any
// request.

test('a taken name, a "/" in it or a taken listen address is refused inline before any request', async ({
	page,
	api
}) => {
	const name = page.getByLabel('Rule name', { exact: true });
	const port = page.getByLabel('Port', { exact: true });
	await page.goto('/#/rules/mirror');
	await expect(heading(page)).toHaveText('mirror');
	await name.fill('office');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(page.locator('#rule-name-error')).toHaveText(
		'A rule with this name already exists.'
	);
	await expect(name).toHaveAttribute('aria-invalid', 'true');
	await expect(name).toBeFocused();
	await expect(unsaved(page)).toBeVisible();
	expect(api.writes).toEqual([]);
	await name.fill('office/2');
	await expect(page.locator('#rule-name-error')).toHaveCount(0);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(page.locator('#rule-name-error')).toHaveText('Names must not contain "/".');

	// Its own name is no clash; office's port is, and so is the web UI's.
	await name.fill('mirror');
	await port.fill('18097');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(page.locator('#listen-port-error')).toHaveText('Already used by rule "office".');
	await expect(port).toBeFocused();
	await port.fill('1088');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(page.locator('#listen-port-error')).toHaveText('Already used by the web UI.');
	expect(api.writes).toEqual([]);

	// lab is disabled: its port is free, and the save goes through.
	await port.fill('18100');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/rules/mirror']);
	expect(api.writes[0].body).toMatchObject({ name: 'mirror', listen: { port: 18100 } });

	await page.goto('/?lang=zh#/rules/mirror');
	await page.getByLabel('规则名称', { exact: true }).fill('office');
	await page.getByLabel('端口', { exact: true }).fill('18097');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(page.locator('#rule-name-error')).toHaveText('已有同名规则。');
	await expect(page.locator('#listen-port-error')).toHaveText('已被规则“office”使用。');
	expect(api.writes).toHaveLength(1);
});

test('a hop URL without a scheme, or an added hop left blank, is marked on the map and in its field, the first to fix the one edited; nothing is sent until fixed', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/office');
	await expect(heading(page)).toHaveText('office');
	const hops = exitHops(page);
	const urls = hopUrls(page);
	const errorOf = async (row: Locator) => page.locator(`#${await row.getAttribute('id')}-error`);
	// The hop this machine dials is the one edited to begin with.
	await expect(hops.nth(0)).toHaveAttribute('aria-current', 'true');
	const first = urls.first();
	await first.fill('127.0.0.1:1080');
	// A plus on the line of a proxy rule opens what can be added there, a hop or a fork, and
	// Escape closes it again.
	const plus = wayMap(page).getByRole('button', { name: 'Add after hop 1', exact: true });
	const offers = wayMap(page).getByRole('group', { name: 'Add after hop 1', exact: true });
	await plus.click();
	await expect(plus).toHaveAttribute('aria-expanded', 'true');
	await expect(offers.getByRole('button')).toHaveText(['Add hop', 'Fork here']);
	await expect(offers.getByRole('button', { name: 'Add hop' })).toBeFocused();
	await page.keyboard.press('Escape');
	await expect(offers).toHaveCount(0);
	await expect(plus).toBeFocused();
	await expect(unsaved(page)).toBeVisible();
	await plus.click();
	// Pressing anything else closes it too.
	await heading(page).click();
	await expect(offers).toHaveCount(0);
	await plus.click();
	await offers.getByRole('button', { name: 'Add hop' }).click();
	await expect(offers).toHaveCount(0);
	// The hop added after the last is the one edited then.
	await expect(hops).toHaveCount(3);
	await expect(hops.nth(2)).toHaveAttribute('aria-current', 'true');
	await expect(hops.nth(2)).toContainText('not filled in');
	await expect(urls).toBeFocused();

	// What does not read is marked on the map, and the first of it is the one edited: its field is
	// there to go to.
	await page.keyboard.press('ControlOrMeta+s');
	await expect(hops.nth(0)).toHaveAttribute('data-invalid');
	await expect(hops.nth(0)).toContainText('needs fixing');
	await expect(hops.nth(1)).not.toHaveAttribute('data-invalid');
	await expect(hops.nth(2)).toHaveAttribute('data-invalid');
	await expect(hops.nth(0)).toHaveAttribute('aria-current', 'true');
	await expect(first).toHaveAttribute('aria-invalid', 'true');
	await expect(await errorOf(first)).toHaveText('Include the scheme (e.g. socks5://host:1080).');
	await expect(first).toBeFocused();
	await expect(urls.nth(1)).not.toHaveAttribute('aria-invalid', /./);
	expect(api.writes).toEqual([]);

	await first.fill('socks5://127.0.0.1:1080');
	await expect(first).not.toHaveAttribute('aria-invalid', /./);
	await expect(await errorOf(first)).toHaveCount(0);
	await expect(hops.nth(0)).not.toHaveAttribute('data-invalid');
	// The next save goes to the hop that is left to fix.
	await page.keyboard.press('ControlOrMeta+s');
	await expect(hops.nth(2)).toHaveAttribute('aria-current', 'true');
	await expect(urls).toBeFocused();
	await expect(urls).toHaveAttribute('aria-invalid', 'true');
	await expect(await errorOf(urls)).toHaveText('Enter a proxy URL.');
	expect(api.writes).toEqual([]);
	// Without it, the hop before it is the one edited.
	await exitPanel(page).getByRole('button', { name: 'Delete hop' }).click();
	await expect(hops).toHaveCount(2);
	await expect(hops.nth(1)).toHaveAttribute('aria-current', 'true');
	await expect(exitPanel(page)).toBeFocused();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/rules/office']);
	// The hop this machine dials is the first on the map and the last written.
	expect(api.writes[0].body).toMatchObject({
		forward: {
			way: [
				{ lb: ['socks5://demo:placeholder@hop-a.example:1080'] },
				{ lb: ['socks5://127.0.0.1:1080', 'ssh://ops@bastion-2.example:22'] }
			]
		}
	});
});
