import {
	cardNames,
	cards,
	chainStages,
	confirmDialog,
	form,
	heading,
	hover,
	LEGACY,
	unsaved
} from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';

// Duplicating a rule from its card and from the editor.

test('Duplicate on a card opens a dirty copy named "<name>-copy"; once its port is free, Save creates it and the overview lists it', async ({
	page,
	api
}) => {
	await page.goto('/');
	const office = cards(page).nth(0);
	const duplicate = office.getByRole('link', { name: 'Duplicate rule' });
	await expect(duplicate).toHaveAttribute('href', '#/new?rule=office');
	await hover(page, duplicate);
	await expect(page.locator('#tooltip')).toHaveText('Duplicate rule');
	await duplicate.click();
	await expect(page).toHaveURL(/#\/new\?rule=office$/);
	await expect(heading(page)).toHaveText('New rule');
	await expect(page.getByLabel('Rule name', { exact: true })).toHaveValue('office-copy');
	await expect(page.getByLabel('Port', { exact: true })).toHaveValue('18097');
	await expect(unsaved(page)).toBeVisible();
	await expect(form(page).locator('[data-form-actions] button')).toHaveText([
		'Save & Apply',
		'Cancel'
	]);
	expect(await chainStages(page)).toContain('Hop 1 · exit node socks5://hop-a.example:1080');

	// The source still holds 127.0.0.1:18097: nothing is sent until the port changes.
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(page.locator('#listen-port-error')).toHaveText('Already used by rule "office".');
	await expect(page.getByLabel('Port', { exact: true })).toBeFocused();
	expect(api.writes).toEqual([]);
	await page.getByLabel('Port', { exact: true }).fill('18197');
	await expect(page.locator('#listen-port-error')).toHaveCount(0);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(page).toHaveURL(/#\/rules\/office-copy$/);
	await expect(heading(page)).toHaveText('office-copy');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.writes).toEqual([
		{
			method: 'POST',
			path: '/apis/configs/rules',
			body: {
				name: 'office-copy',
				listen: { host: '127.0.0.1', port: 18197, protocols: LEGACY },
				forward: {
					way: [
						{ lb: ['socks5://demo:placeholder@hop-a.example:1080'] },
						{ lb: ['ssh://ops@bastion.example:22', 'ssh://ops@bastion-2.example:22'] }
					]
				}
			}
		}
	]);

	await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link').click();
	await expect(cardNames(page)).toHaveText(['office', 'mirror', 'db-tunnel', 'lab', 'office-copy']);
	await expect(cards(page).nth(4)).toContainText('127.0.0.1:18197');
	await expect(cards(page).nth(4).getByRole('link', { name: 'Duplicate rule' })).toHaveAttribute(
		'href',
		'#/new?rule=office-copy'
	);
});

test('the editor duplicates through the router: a dirty draft asks first, a clean one opens the copy', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/mirror');
	await expect(heading(page)).toHaveText('mirror');
	await page.getByLabel('Port', { exact: true }).fill('18198');
	await page.getByRole('button', { name: 'Duplicate rule' }).click();
	await expect(confirmDialog(page)).toContainText('Discard unsaved changes?');
	await confirmDialog(page).getByRole('button', { name: 'Cancel' }).click();
	await expect(page).toHaveURL(/#\/rules\/mirror$/);
	await expect(page.getByLabel('Port', { exact: true })).toHaveValue('18198');

	await page.getByLabel('Port', { exact: true }).fill('18098');
	await expect(unsaved(page)).toHaveCount(0);
	await page.getByRole('button', { name: 'Duplicate rule' }).click();
	await expect(page).toHaveURL(/#\/new\?rule=mirror$/);
	await expect(heading(page)).toHaveText('New rule');
	await expect(page.getByLabel('Rule name', { exact: true })).toHaveValue('mirror-copy');
	await expect(page.getByLabel('Target port', { exact: true })).toHaveValue('5432');
	await expect(unsaved(page)).toBeVisible();
	await expect(page.getByRole('button', { name: 'Duplicate rule' })).toHaveCount(0);
	expect(api.writes).toEqual([]);

	await page.goto('/?lang=zh#/');
	await expect(cards(page).nth(0).getByRole('link', { name: '复制规则' })).toHaveAttribute(
		'href',
		'#/new?rule=office'
	);
});
