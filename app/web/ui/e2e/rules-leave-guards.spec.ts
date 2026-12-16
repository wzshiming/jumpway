import {
	cardNames,
	cards,
	confirmDialog,
	dialogs,
	expected400,
	form,
	heading,
	newRule,
	unsaved,
	writes
} from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';

// The dirty-leave guards of the rule editor: the in-app dialog, the native confirm on Back and the
// Cancel button.

test('a dirty editor asks before leaving: custom dialog in-app, native confirm on Back', async ({
	page,
	api
}) => {
	const native = dialogs(page);
	await page.goto('/');
	await cards(page).nth(0).getByRole('link', { name: 'office' }).click();
	await expect(heading(page)).toHaveText('office');
	await page.getByLabel('Port', { exact: true }).fill('18197');
	await expect(unsaved(page)).toBeVisible();

	await page
		.getByRole('navigation', { name: 'Navigation' })
		.getByRole('link', { name: 'Proxy Servers' })
		.click();
	await expect(confirmDialog(page)).toContainText('Discard unsaved changes?');
	await confirmDialog(page).getByRole('button', { name: 'Cancel' }).click();
	await expect(page).toHaveURL(/#\/rules\/office$/);
	await expect(page.getByLabel('Port', { exact: true })).toHaveValue('18197');
	expect(native.seen).toEqual([]);

	await page.goBack();
	await expect.poll(() => native.seen).toEqual(['confirm Discard unsaved changes?']);
	await expect(page).toHaveURL(/#\/rules\/office$/);
	await expect(page.getByLabel('Port', { exact: true })).toHaveValue('18197');

	native.control.accept = true;
	await page.goBack();
	await expect(page).toHaveURL(/#\/$/);
	await expect(heading(page)).toHaveText('Rules');
	expect(native.seen).toHaveLength(2);

	await page.goForward();
	await expect(heading(page)).toHaveText('office');
	await expect(page.getByLabel('Port', { exact: true })).toHaveValue('18097');
	await page.getByLabel('Port', { exact: true }).fill('18198');
	await page
		.getByRole('navigation', { name: 'Navigation' })
		.getByRole('link', { name: 'Proxy Servers' })
		.click();
	await confirmDialog(page).getByRole('button', { name: 'Confirm' }).click();
	await expect(page).toHaveURL(/#\/hosts$/);
	expect(api.writes).toEqual([]);
	expect(native.seen).toHaveLength(2);
});

test('Cancel sits between Save & Apply and Duplicate/Delete: clean leaves at once, dirty asks, a save in flight holds it, Enter never triggers it', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expected400;
	const native = dialogs(page);
	const cancel = () => form(page).getByRole('button', { name: 'Cancel', exact: true });
	// The editor shows before its own reads answer; leaving while they are in flight aborts them, and
	// Chrome reports an aborted fetch as a failed request. Each visit leaves once they are done.
	const editorLoaded = () =>
		Promise.all(
			['/apis/configs/rules/office', '/apis/configs/web-ui'].map((path) =>
				page.waitForResponse((response) => new URL(response.url()).pathname === path)
			)
		);
	let loaded = editorLoaded();
	await page.goto('/#/rules/office');
	await expect(heading(page)).toHaveText('office');
	await loaded;
	await expect(form(page).locator('[data-form-actions] button')).toHaveText([
		'Save & Apply',
		'Cancel',
		'Duplicate rule',
		'Delete'
	]);
	await expect(cancel()).toHaveAttribute('type', 'button');
	await expect(cancel()).toHaveCSS('height', '32px');
	await cancel().click();
	await expect(page).toHaveURL(/#\/$/);
	await expect(heading(page)).toHaveText('Rules');
	await expect(cards(page)).toHaveCount(4);
	expect(api.writes).toEqual([]);

	// Back lands on the editor: Cancel was an ordinary navigation, not a replaced entry.
	loaded = editorLoaded();
	await page.goBack();
	await expect(heading(page)).toHaveText('office');
	await loaded;
	await page.goForward();
	await expect(heading(page)).toHaveText('Rules');
	await newRule(page).click();
	await expect(heading(page)).toHaveText('New rule');
	await expect(form(page).locator('[data-form-actions] button')).toHaveText([
		'Save & Apply',
		'Cancel'
	]);
	const name = page.getByLabel('Rule name', { exact: true });
	await name.fill('draft');
	await expect(unsaved(page)).toBeVisible();
	// Enter inside a field submits through Save & Apply (the port is invalid, so nothing is sent).
	await page.getByLabel('Port', { exact: true }).fill('70000');
	await page.getByLabel('Port', { exact: true }).press('Enter');
	await expect(page.locator('#listen-port-error')).toBeVisible();
	await expect(page).toHaveURL(/#\/new$/);
	expect(api.writes).toEqual([]);

	await cancel().focus();
	await page.keyboard.press('Enter');
	await expect(confirmDialog(page)).toContainText('Discard unsaved changes?');
	await confirmDialog(page).getByRole('button', { name: 'Cancel' }).click();
	await expect(confirmDialog(page)).toHaveCount(0);
	await expect(page).toHaveURL(/#\/new$/);
	await expect(name).toHaveValue('draft');
	await expect(page.getByLabel('Port', { exact: true })).toHaveValue('70000');
	await expect(unsaved(page)).toBeVisible();
	expect(native.seen).toEqual([]);

	// While the POST is held every footer control waits, Cancel included.
	await page.getByLabel('Port', { exact: true }).fill('18104');
	let release!: () => void;
	api.delay.set(
		'POST /apis/configs/rules',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(cancel()).toBeDisabled();
	await expect(page.getByRole('button', { name: 'Save & Apply' })).toBeDisabled();
	release();
	await expect(page).toHaveURL(/#\/rules\/draft$/);
	await expect(cancel()).toBeEnabled();
	expect(writes(api)).toEqual(['POST /apis/configs/rules']);

	// A rejected save leaves the form dirty: Cancel still asks, and discarding sends nothing more.
	api.fail.set(
		'PUT /apis/configs/rules/draft',
		'reload failed: listen tcp 127.0.0.1:18105: bind: address already in use'
	);
	await page.getByLabel('Port', { exact: true }).fill('18105');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(page.getByRole('main').getByRole('alert')).toContainText('already in use');
	await cancel().click();
	await confirmDialog(page).getByRole('button', { name: 'Confirm' }).click();
	await expect(page).toHaveURL(/#\/$/);
	await expect(cardNames(page)).toHaveText(['office', 'mirror', 'db-tunnel', 'lab', 'draft']);
	await expect(cards(page).nth(4)).toContainText('127.0.0.1:18104');
	expect(writes(api)).toEqual(['POST /apis/configs/rules', 'PUT /apis/configs/rules/draft']);
	expect(native.seen).toEqual([]);
});
