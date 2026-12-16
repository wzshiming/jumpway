import type { Locator } from '@playwright/test';
import { exitEditor, heading, unsaved, writes } from './fixtures/rulesPage.ts';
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

test('a hop URL without a scheme, or an added hop left blank, is marked inline and focused; nothing is sent until fixed', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/office');
	await expect(heading(page)).toHaveText('office');
	const rows = page.locator('input[id^="exit-url-"]');
	const first = rows.first();
	await first.fill('127.0.0.1:1080');
	await exitEditor(page).getByRole('button', { name: 'Add hop' }).click();
	await expect(rows).toHaveCount(4);
	await page.keyboard.press('ControlOrMeta+s');
	const errorOf = async (row: Locator) => page.locator(`#${await row.getAttribute('id')}-error`);
	await expect(first).toHaveAttribute('aria-invalid', 'true');
	await expect(await errorOf(first)).toHaveText('Include the scheme (e.g. socks5://host:1080).');
	await expect(first).toBeFocused();
	await expect(rows.nth(1)).not.toHaveAttribute('aria-invalid', /./);
	await expect(rows.nth(3)).toHaveAttribute('aria-invalid', 'true');
	await expect(await errorOf(rows.nth(3))).toHaveText('Enter a proxy URL.');
	expect(api.writes).toEqual([]);

	await first.fill('socks5://127.0.0.1:1080');
	await expect(first).not.toHaveAttribute('aria-invalid', /./);
	await expect(await errorOf(first)).toHaveCount(0);
	await exitEditor(page)
		.locator('li[id^="exit-hop-"]')
		.nth(2)
		.getByRole('button', { name: 'Delete hop' })
		.click();
	await expect(rows).toHaveCount(3);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/rules/office']);
	expect(api.writes[0].body).toMatchObject({
		forward: {
			way: [
				{ lb: ['socks5://127.0.0.1:1080'] },
				{ lb: ['ssh://ops@bastion.example:22', 'ssh://ops@bastion-2.example:22'] }
			]
		}
	});
});
