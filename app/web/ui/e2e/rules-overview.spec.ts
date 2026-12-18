import { rulesFixture } from './fixtures/api.ts';
import {
	cardNames,
	cards,
	confirmDialog,
	expected400,
	form,
	heading,
	hover,
	LEGACY,
	newRule,
	unsaved,
	writes
} from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';
import { count } from './mockApi.ts';

// The rule cards on the overview in real Chrome against the stateful mock: their contents, delete,
// the empty states, and a rule created, renamed and managed from there.

test('the overview cards carry state, name, mode, address, target and chain size; delete asks first', async ({
	page,
	api
}) => {
	await page.goto('/');
	await expect(heading(page)).toHaveText('Rules');
	await expect(page).toHaveTitle('Rules · JumpWay');
	await expect(cards(page)).toHaveCount(4);
	await expect(cards(page).locator('[data-state]')).toHaveText([
		'Running',
		'Running',
		'Retrying (3)',
		'Disabled'
	]);
	const office = cards(page).nth(0);
	await expect(office.getByRole('link', { name: 'office' })).toHaveAttribute(
		'href',
		'#/rules/office'
	);
	await expect(office).toContainText('Proxy');
	await expect(office).toContainText('127.0.0.1:18097');
	await expect(office).toContainText('bastion.example ssh +1');
	const tunnel = cards(page).nth(2);
	await expect(tunnel.locator('header p')).toHaveText(/^\s*Port forward\s*$/);
	await expect(tunnel).toContainText('edge.example ssh');
	await expect(tunnel).toContainText('0.0.0.0:18099');
	await expect(tunnel.locator('[data-way-line="listen"] [data-hop]')).toHaveCount(1);
	await expect(tunnel.locator('[data-way-direct]')).toHaveText('direct');
	await expect(tunnel).toContainText('127.0.0.1:5432');
	await expect(office.getByRole('link', { name: 'Edit' })).toHaveAttribute(
		'href',
		'#/rules/office'
	);
	await expect(office.getByRole('link', { name: 'Traffic by Rule' })).toHaveAttribute(
		'href',
		'#/stats?rule=office'
	);
	await hover(page, office.getByRole('button', { name: 'Delete' }));
	await expect(page.locator('#tooltip')).toHaveText('Delete');

	const mirror = cards(page).nth(1);
	await mirror.getByRole('button', { name: 'Delete' }).click();
	await expect(confirmDialog(page)).toContainText('Delete rule "mirror"?');
	// While the question is open the card's own switch and Delete wait; the others do not.
	await expect(mirror.getByRole('switch', { name: 'Enabled' })).toBeDisabled();
	await expect(cards(page).nth(0).getByRole('switch', { name: 'Enabled' })).toBeEnabled();
	await confirmDialog(page).getByRole('button', { name: 'Cancel' }).click();
	await expect(confirmDialog(page)).toHaveCount(0);
	await expect(cards(page)).toHaveCount(4);
	await expect(mirror.getByRole('switch', { name: 'Enabled' })).toBeEnabled();
	expect(api.writes).toEqual([]);

	await mirror.getByRole('button', { name: 'Delete' }).click();
	await confirmDialog(page).getByRole('button', { name: 'Delete' }).click();
	await expect(cards(page)).toHaveCount(3);
	await expect(cardNames(page)).toHaveText(['office', 'db-tunnel', 'lab']);
	// mirror was running: the re-read status counts it out as well.
	await expect(page.locator('[data-kpi="rules"]')).toHaveText('1 Running');
	await expect(page.locator('[data-kpi="rule-states"]')).toHaveText(
		'3 configured · 1 Retrying · 1 Disabled'
	);
	expect(writes(api)).toEqual(['DELETE /apis/configs/rules/mirror']);
	await expect(page.getByRole('status').filter({ hasText: 'Rule deleted.' })).toBeVisible();
	await expect(page).toHaveURL(/#\/$/);
	expect(count(api, 'GET /apis/configs/status')).toBeGreaterThanOrEqual(2);
	expect(count(api, 'GET /apis/configs/rules')).toBeGreaterThanOrEqual(2);

	await expect(
		page.getByRole('main').locator('header').getByRole('link', { name: 'New rule' })
	).toHaveCount(0);
	const rulesRegion = page.getByRole('region', { name: 'Rules', exact: true });
	const grid = rulesRegion.locator('> div');
	expect(
		await grid.evaluate((element) =>
			Array.from(element.children, (child) => [child.tagName, child.getAttribute('href')])
		)
	).toEqual([
		['ARTICLE', null],
		['ARTICLE', null],
		['ARTICLE', null],
		['A', '#/new']
	]);
	// Leaving early aborts the delete's list re-read.
	await expect(rulesRegion).toHaveAttribute('aria-busy', 'false');
	await cards(page).last().getByRole('button', { name: 'Delete' }).focus();
	await page.keyboard.press('Tab');
	await expect(newRule(page)).toBeFocused();
	await expect(newRule(page)).toHaveCSS('outline-style', 'solid');
	const peers = page.waitForResponse('**/apis/configs/rules');
	await page.keyboard.press('Enter');
	await expect(page).toHaveURL(/#\/new$/);
	await expect(heading(page)).toHaveText('New rule');
	expect(await (await peers).finished()).toBeNull();
	await page.goBack();
	await expect(page).toHaveURL(/#\/$/);
	await expect(rulesRegion).toHaveAttribute('aria-busy', 'false');
	const reloadedPeers = page.waitForResponse('**/apis/configs/rules');
	await newRule(page).click();
	await expect(page).toHaveURL(/#\/new$/);
	await expect(heading(page)).toHaveText('New rule');
	expect(await (await reloadedPeers).finished()).toBeNull();
});

test('an empty overview and an unknown rule show their empty states', async ({
	page,
	api,
	failures
}) => {
	api.rules = [];
	await page.goto('/#/rules');
	await expect(page).toHaveURL(/#\/$/);
	await expect(newRule(page)).toHaveCount(1);
	await expect(newRule(page)).toBeVisible();
	await expect(cards(page)).toHaveCount(0);
	await expect(page.getByRole('main')).not.toContainText('No rules yet.');

	failures.allow = expected400;
	await page.goto('/#/rules/ghost');
	const banner = page.getByRole('main').getByRole('alert');
	await expect(banner).toContainText('Rule "ghost" was not found.');
	await expect(banner.getByRole('link', { name: 'Rules' })).toHaveAttribute('href', '#/');
	await expect(form(page)).toHaveCount(0);
});

test('create from the overview, rename in the editor, then manage the new card from the overview', async ({
	page,
	api
}) => {
	await page.goto('/');
	await newRule(page).click();
	await expect(page).toHaveURL(/#\/new$/);
	await expect(heading(page)).toHaveText('New rule');
	await expect(page.getByRole('button', { name: 'Delete' })).toHaveCount(0);
	await expect(page.getByLabel('Rule name', { exact: true })).toHaveValue('');
	await expect(page.getByLabel('Host', { exact: true })).toHaveValue('127.0.0.1');
	await expect(page.getByLabel('Port', { exact: true })).toHaveValue('0');
	await expect(unsaved(page)).toHaveCount(0);

	// Validation happens before any request.
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(page.getByLabel('Rule name', { exact: true })).toBeFocused();
	await expect(page.getByText('Rule name is required.')).toBeVisible();
	expect(api.writes).toEqual([]);

	await page.getByLabel('Rule name', { exact: true }).fill('lab 2');
	await page.getByLabel('Port', { exact: true }).fill('18101');
	await page.getByLabel('Username', { exact: true }).fill('demo');
	await page.getByLabel('Password', { exact: true }).fill('placeholder');
	await expect(unsaved(page)).toBeVisible();
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(page).toHaveURL(/#\/rules\/lab%202$/);
	await expect(heading(page)).toHaveText('lab 2');
	expect(api.writes).toEqual([
		{
			method: 'POST',
			path: '/apis/configs/rules',
			body: {
				name: 'lab 2',
				listen: {
					host: '127.0.0.1',
					port: 18101,
					username: 'demo',
					password: 'placeholder',
					protocols: LEGACY
				},
				forward: {}
			}
		}
	]);
	await expect(page.getByRole('status').filter({ hasText: 'Saved and applied.' })).toBeVisible();
	await expect(unsaved(page)).toHaveCount(0);
	await expect(page.getByLabel('Rule name', { exact: true })).toHaveValue('lab 2');
	await expect(page.getByRole('button', { name: 'Delete' })).toBeVisible();

	// Rename: PUT to the old name with the new body, then the route follows.
	await page.getByLabel('Rule name', { exact: true }).fill('lab-2');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(page).toHaveURL(/#\/rules\/lab-2$/);
	await expect(heading(page)).toHaveText('lab-2');
	expect(writes(api)).toEqual(['POST /apis/configs/rules', 'PUT /apis/configs/rules/lab%202']);
	expect(api.writes[1].body).toMatchObject({ name: 'lab-2' });
	expect(api.rules.map((rule) => rule.name)).toEqual([
		...rulesFixture.map((rule) => rule.name),
		'lab-2'
	]);

	// The breadcrumb leads home, where the new card is edited and deleted like any other.
	await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link').click();
	await expect(page).toHaveURL(/#\/$/);
	await expect(heading(page)).toHaveText('Rules');
	const created = cards(page).filter({
		has: page.getByRole('link', { name: 'lab-2', exact: true })
	});
	await expect(created).toHaveCount(1);
	await expect(created).toContainText('127.0.0.1:18101');
	await expect(created.getByRole('link', { name: 'Edit' })).toHaveAttribute(
		'href',
		'#/rules/lab-2'
	);
	await created.getByRole('button', { name: 'Delete' }).click();
	await expect(confirmDialog(page)).toContainText('Delete rule "lab-2"?');
	await confirmDialog(page).getByRole('button', { name: 'Cancel' }).click();
	await expect(created).toHaveCount(1);
	expect(api.writes).toHaveLength(2);
	await created.getByRole('button', { name: 'Delete' }).click();
	await confirmDialog(page).getByRole('button', { name: 'Delete' }).click();
	await expect(created).toHaveCount(0);
	await expect(cards(page)).toHaveCount(4);
	await expect(page).toHaveURL(/#\/$/);
	expect(writes(api).at(-1)).toBe('DELETE /apis/configs/rules/lab-2');
	await expect(page.getByRole('status').filter({ hasText: 'Rule deleted.' })).toBeVisible();
});
