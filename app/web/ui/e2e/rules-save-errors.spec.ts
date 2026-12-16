import {
	cardNames,
	cards,
	confirmDialog,
	expected400,
	heading,
	unsaved,
	writes
} from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';
import { count } from './mockApi.ts';

// Saving and deleting a rule when the API refuses or only partly succeeds (in real Chrome against
// the stateful mock, failures injected).

test('a 400 keeps the form dirty on its route and shows the redacted message', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expected400;
	await page.goto('/#/rules/mirror');
	api.fail.set(
		'PUT /apis/configs/rules/mirror',
		'rules[1].forward.way[0]: invalid proxy URL "socks5://demo:placeholder@bad:port": parse error'
	);
	await page.getByLabel('Port', { exact: true }).fill('18197');
	await page.keyboard.press('ControlOrMeta+s');
	const banner = page.getByRole('main').getByRole('alert');
	await expect(banner).toContainText('invalid proxy URL "socks5://xxxxx@bad:port"');
	expect(await page.content()).not.toContain('demo:placeholder@bad');
	await expect(unsaved(page)).toBeVisible();
	await expect(page).toHaveURL(/#\/rules\/mirror$/);
	await expect(page.getByLabel('Port', { exact: true })).toHaveValue('18197');
	expect(writes(api)).toEqual(['PUT /apis/configs/rules/mirror']);

	// The same body is retried once the backend accepts it; nothing was duplicated.
	api.fail.clear();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	await expect(banner).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/rules/mirror', 'PUT /apis/configs/rules/mirror']);
});

test('"saved, but" leaves the form clean with a persistent warning and retries as a PUT', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expected400;
	await page.goto('/#/new');
	api.fail.set(
		'POST /apis/configs/rules',
		'saved, but reload failed: listen tcp 127.0.0.1:18102: bind: address already in use'
	);
	await page.getByLabel('Rule name', { exact: true }).fill('clash');
	await page.getByLabel('Port', { exact: true }).fill('18102');
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(page).toHaveURL(/#\/rules\/clash$/);
	await expect(heading(page)).toHaveText('clash');
	const warning = page.getByRole('alert').filter({ hasText: 'saved, but reload failed' });
	await expect(warning).toBeVisible();
	await expect(unsaved(page)).toHaveCount(0);
	expect(writes(api)).toEqual(['POST /apis/configs/rules']);

	await page.getByLabel('Port', { exact: true }).fill('18103');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(writes(api)).toEqual(['POST /apis/configs/rules', 'PUT /apis/configs/rules/clash']);
	expect(api.rules.find((rule) => rule.name === 'clash')?.listen.port).toBe(18103);
	// The warning stays until dismissed.
	await expect(warning).toBeVisible();
	await warning.getByRole('button', { name: 'Dismiss' }).click();
	await expect(warning).toHaveCount(0);
});

test('a "saved, but" delete is a delete: the list refreshes, the dirty editor returns clean', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expected400;
	const reloadFailed =
		'saved, but reload failed: listen tcp 127.0.0.1:18097: bind: address already in use';
	const warnings = page.getByRole('alert').filter({ hasText: reloadFailed });
	// Fires the app's beforeunload handler; true only while the editor is armed (dirty).
	const armed = () =>
		page.evaluate(() => !window.dispatchEvent(new Event('beforeunload', { cancelable: true })));

	await page.goto('/');
	await expect(cards(page)).toHaveCount(4);
	api.fail.set('DELETE /apis/configs/rules/mirror', reloadFailed);
	await cards(page).nth(1).getByRole('button', { name: 'Delete' }).click();
	await confirmDialog(page).getByRole('button', { name: 'Delete' }).click();
	await expect(cardNames(page)).toHaveText(['office', 'db-tunnel', 'lab']);
	await expect(warnings).toHaveCount(1);
	await expect(page.getByRole('status').filter({ hasText: 'Rule deleted.' })).toHaveCount(0);
	expect(writes(api)).toEqual(['DELETE /apis/configs/rules/mirror']);
	const statusReads = count(api, 'GET /apis/configs/status');
	expect(statusReads).toBeGreaterThanOrEqual(2);

	api.fail.set('DELETE /apis/configs/rules/lab', reloadFailed);
	await cards(page).nth(2).getByRole('link', { name: 'lab', exact: true }).click();
	await expect(heading(page)).toHaveText('lab');
	await page.getByLabel('Rule name', { exact: true }).fill('lab-2');
	await expect(unsaved(page)).toBeVisible();
	expect(await armed()).toBe(true);
	await page.getByRole('button', { name: 'Delete', exact: true }).click();
	await confirmDialog(page).getByRole('button', { name: 'Delete' }).click();
	await expect(page).toHaveURL(/#\/$/);
	await expect(heading(page)).toHaveText('Rules');
	await expect(cardNames(page)).toHaveText(['office', 'db-tunnel']);
	await expect(warnings).toHaveCount(2);
	await expect(confirmDialog(page)).toHaveCount(0);
	expect(await armed()).toBe(false);
	expect(writes(api)).toEqual([
		'DELETE /apis/configs/rules/mirror',
		'DELETE /apis/configs/rules/lab'
	]);
	expect(count(api, 'GET /apis/configs/status')).toBeGreaterThan(statusReads);
});
