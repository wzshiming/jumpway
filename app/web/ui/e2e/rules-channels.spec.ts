import {
	cards,
	chainStages,
	confirmDialog,
	exitEditor,
	LEGACY,
	unsaved,
	wayMap
} from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';

// Virtual endpoints: channels pairing an exit listener with an entry, on the cards, the editor and
// the statistics.

test('virtual endpoints: a channel pairs an exit listener with an entry; cards and stats link the peers and warn once the exit is disabled or gone', async ({
	page,
	api
}) => {
	const listen = page.getByRole('group', { name: 'Entry', exact: true });
	const exit = page.getByRole('group', { name: 'Forward target', exact: true });
	const peers = page.locator('[data-virtual-peers]');
	// The page shown reads the rules: leaving it before the answer aborts the read, which is reported.
	const rulesRead = () =>
		page.waitForResponse(
			(response) =>
				response.request().method() === 'GET' &&
				new URL(response.url()).pathname === '/apis/configs/rules'
		);

	await page.goto('/#/new');
	await page.getByLabel('Rule name', { exact: true }).fill('shared-exit');
	// Arrow keys move the segment like any radio group.
	await listen.getByRole('radio', { name: 'Port on this machine' }).focus();
	await page.keyboard.press('ArrowRight');
	await expect(listen.getByRole('radio', { name: 'Virtual channel' })).toBeChecked();
	await expect(page.getByLabel('Host', { exact: true })).toHaveCount(0);
	await expect(page.getByLabel('Port', { exact: true })).toHaveCount(0);
	await expect(wayMap(page).locator('[data-way-line="listen"] [data-gap]')).toHaveCount(0);
	await listen.getByLabel('Channel', { exact: true }).fill('exit');
	await page.getByLabel('Username', { exact: true }).fill('demo');
	await page.getByLabel('Password', { exact: true }).fill('placeholder');
	expect(await chainStages(page)).toEqual([
		'Clients virtual://exit Virtual channel',
		'This machine',
		'Target'
	]);
	await expect(peers).toHaveCount(0);
	const editorRead = rulesRead();
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(page).toHaveURL(/#\/rules\/shared-exit$/);
	await editorRead;
	await expect(listen.getByRole('radio', { name: 'Virtual channel' })).toBeChecked();
	await expect(listen.getByLabel('Channel', { exact: true })).toHaveValue('exit');
	await expect(unsaved(page)).toHaveCount(0);

	await page.goto('/#/new');
	await page.getByLabel('Rule name', { exact: true }).fill('lan-entry');
	await page.getByLabel('Port', { exact: true }).fill('18101');
	await page.getByRole('radio', { name: 'Port forward' }).check();
	await exit.getByRole('radio', { name: 'Virtual channel' }).check();
	await expect(page.getByLabel('Target host', { exact: true })).toHaveCount(0);
	// No hop leads into a channel: the way out takes none.
	await expect(wayMap(page).locator('[data-way-line="exit"] [data-gap]')).toHaveCount(0);
	await expect(exitEditor(page).locator('#exit-dns')).toHaveCount(0);
	await exit.getByLabel('Channel', { exact: true }).fill('missing');
	await expect(peers).toHaveText('No enabled rule listens on this channel.');
	await exit.getByLabel('Channel', { exact: true }).fill('exit');
	await expect(peers).toContainText('Exit rule');
	await expect(peers.getByRole('link', { name: 'shared-exit' })).toHaveAttribute(
		'href',
		'#/stats?rule=shared-exit'
	);
	expect(await chainStages(page)).toEqual([
		'Clients 127.0.0.1:18101',
		'This machine',
		'Target virtual://exit Virtual channel'
	]);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(page).toHaveURL(/#\/rules\/lan-entry$/);
	await expect(page.getByLabel('Rule name', { exact: true })).toHaveValue('lan-entry');
	await expect(peers.getByRole('link', { name: 'shared-exit' })).toBeVisible();
	expect(api.writes).toEqual([
		{
			method: 'POST',
			path: '/apis/configs/rules',
			body: {
				name: 'shared-exit',
				listen: {
					host: '',
					port: 0,
					virtual: 'exit',
					username: 'demo',
					password: 'placeholder',
					protocols: LEGACY
				},
				forward: {}
			}
		},
		{
			method: 'POST',
			path: '/apis/configs/rules',
			body: {
				name: 'lan-entry',
				listen: { host: '127.0.0.1', port: 18101 },
				forward: { virtual: 'exit' }
			}
		}
	]);

	// The exit editor now lists its incoming entry.
	await page.goto('/#/rules/shared-exit');
	await expect(peers).toContainText('Incoming rules');
	await expect(peers.getByRole('link', { name: 'lan-entry' })).toHaveAttribute(
		'href',
		'#/stats?rule=lan-entry'
	);

	const exitCard = cards(page).filter({
		has: page.locator('header a', { hasText: 'shared-exit' })
	});
	const entryCard = cards(page).filter({ has: page.locator('header a', { hasText: 'lan-entry' }) });
	for (const viewport of [
		{ width: 1280, height: 800 },
		{ width: 375, height: 812 }
	]) {
		await page.setViewportSize(viewport);
		await page.goto(`/?w=${viewport.width}#/`);
		await expect(cards(page)).toHaveCount(6);
		await expect(exitCard).toContainText('Proxy');
		await expect(exitCard).toContainText('virtual://exit');
		await expect(exitCard.locator('[data-state]')).toHaveText('Running');
		await expect(exitCard.locator('[data-virtual-peers]')).toContainText('Incoming rules');
		await expect(
			exitCard.locator('[data-virtual-peers]').getByRole('link', { name: 'lan-entry' })
		).toHaveAttribute('href', '#/stats?rule=lan-entry');
		await expect(entryCard).toContainText('Port forward');
		await expect(entryCard).toContainText('127.0.0.1:18101');
		await expect(entryCard).toContainText('virtual://exit');
		await expect(
			entryCard.locator('[data-virtual-peers]').getByRole('link', { name: 'shared-exit' })
		).toHaveAttribute('href', '#/stats?rule=shared-exit');
		await page.goto('/#/stats');
		// A peer is the usual rule chip: its card leads on to the rule's editor.
		await page
			.locator('main article[data-rule="lan-entry"] [data-virtual-peers]')
			.getByRole('link', { name: 'shared-exit' })
			.hover({ timeout: 5000 });
		await page
			.locator('#inspect[data-inspect="rule"]')
			.getByRole('link', { name: 'Edit rule' })
			.click();
		await expect(page).toHaveURL(/#\/rules\/shared-exit$/);
		await expect(page.getByLabel('Rule name', { exact: true })).toHaveValue('shared-exit');
		await expect(peers.getByRole('link', { name: 'lan-entry' })).toBeVisible();
		await page.goto('/#/stats');
		// A peer is the usual rule chip: its card leads on to the rule's editor.
		await page
			.locator('main article[data-rule="shared-exit"] [data-virtual-peers]')
			.getByRole('link', { name: 'lan-entry' })
			.hover({ timeout: 5000 });
		await page
			.locator('#inspect[data-inspect="rule"]')
			.getByRole('link', { name: 'Edit rule' })
			.click();
		await expect(page).toHaveURL(/#\/rules\/lan-entry$/);
		await expect(page.getByLabel('Rule name', { exact: true })).toHaveValue('lan-entry');
		await expect(peers.getByRole('link', { name: 'shared-exit' })).toBeVisible();
	}

	// Disabling the exit leaves the entry dangling; deleting it keeps it so.
	await page.goto('/#/');
	await exitCard.getByRole('switch', { name: 'Enabled' }).click();
	await expect(exitCard.locator('[data-state]')).toHaveText('Disabled');
	await expect(entryCard.locator('[data-virtual-peers]')).toHaveText(
		'No enabled rule listens on this channel.'
	);
	await exitCard.getByRole('button', { name: 'Delete' }).click();
	const deletedRead = rulesRead();
	await confirmDialog(page).getByRole('button', { name: 'Delete' }).click();
	await expect(cards(page)).toHaveCount(5);
	await deletedRead;
	await expect(entryCard.locator('[data-virtual-peers]')).toHaveText(
		'No enabled rule listens on this channel.'
	);

	const statsRead = rulesRead();
	await page.goto('/#/stats');
	await statsRead;
	const row = page.locator('main article[data-rule="lan-entry"]');
	await expect(row.locator('[data-mode]')).toHaveText('Port forward');
	await expect(row.locator('[data-address]')).toHaveText(
		/127\.0\.0\.1:18101\s*→\s*virtual:\/\/exit/
	);
	await expect(row.locator('[data-virtual-peers]')).toHaveText(
		'No enabled rule listens on this channel.'
	);

	await page.goto('/#/rules/lan-entry');
	await expect(exit.getByRole('radio', { name: 'Virtual channel' })).toBeChecked();
	await expect(exit.getByLabel('Channel', { exact: true })).toHaveValue('exit');
	await expect(peers).toHaveText('No enabled rule listens on this channel.');
});
