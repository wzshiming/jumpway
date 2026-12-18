import {
	chainStages,
	exitHops,
	exitLine,
	exitPanel,
	heading,
	hopUrls,
	hover,
	LEGACY,
	shoot,
	unsaved,
	wayMap
} from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';

// The rule editor in real Chrome against the stateful mock: mode switches, the map of the exit
// chain with the hop that is edited beside it, and the spacing of the listen and exit sections.

test('mode switches hide credentials and reveal the target; the body follows the mode', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/lab');
	await expect(page.getByLabel('Username', { exact: true })).toHaveValue('demo');
	await expect(page.getByLabel('Password', { exact: true })).toHaveValue('placeholder');
	await expect(page.getByLabel('Password', { exact: true })).toHaveAttribute('type', 'password');
	await expect(page.getByRole('switch', { name: 'Enabled' })).not.toBeChecked();
	await expect(page.getByRole('radio', { name: 'Proxy' })).toBeChecked();

	await page.getByRole('radio', { name: 'Port forward' }).check();
	await expect(page.getByLabel('Username', { exact: true })).toHaveCount(0);
	await expect(page.getByText('Credentials apply to proxy rules only')).toBeVisible();
	await page.getByLabel('Target host', { exact: true }).fill('db.internal');
	await page.getByLabel('Target port', { exact: true }).fill('5432');
	expect(await exitLine(page)).toBe('This machine direct Target db.internal:5432');
	await page.getByRole('switch', { name: 'Enabled' }).check();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.writes).toEqual([
		{
			method: 'PUT',
			path: '/apis/configs/rules/lab',
			body: {
				name: 'lab',
				listen: { host: '127.0.0.1', port: 18100 },
				forward: { host: 'db.internal', port: 5432 }
			}
		}
	]);

	// Back to proxy mode: the credential draft is still there and the target is dropped.
	await page.getByRole('radio', { name: 'Proxy' }).check();
	await expect(page.getByLabel('Username', { exact: true })).toHaveValue('demo');
	await page.keyboard.press('ControlOrMeta+s');
	await expect.poll(() => api.writes.length).toBe(2);
	expect(api.writes[1].body).toEqual({
		name: 'lab',
		listen: {
			host: '127.0.0.1',
			port: 18100,
			username: 'demo',
			password: 'placeholder',
			protocols: LEGACY
		},
		forward: {}
	});
});

test('hops: add on the map, add URLs, reorder and remove, one hop edited at a time; ChainFlow lists exit hops last-dialed first', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/db-tunnel');
	const hops = exitHops(page);
	const panel = exitPanel(page);
	const urls = hopUrls(page);
	await expect(hops).toHaveCount(0);
	expect(await exitLine(page)).toBe('This machine direct Target 127.0.0.1:5432');
	expect(await chainStages(page)).toEqual([
		'Clients 0.0.0.0:18099',
		'Hop 1 · binds the port · dialed from this machine ssh://edge.example:22',
		'This machine',
		'Direct',
		'Target 127.0.0.1:5432'
	]);

	// With nothing on the way, what it can begin with is offered where a hop would be edited.
	await expect(panel).toContainText('No hop yet: this machine connects directly.');
	await panel.getByRole('button', { name: 'Add hop' }).click();
	await expect(urls).toHaveCount(1);
	await expect(urls).toBeFocused();
	await urls.fill('ssh://ops@entry.example:22');
	await expect(hops).toHaveText([/entry\.example\s*ssh/]);
	await expect(hops).toHaveAttribute('aria-current', 'true');
	// The map reads left to right as connections pass it. A plus on the line adds there: after the
	// hop there is, the new one is the exit node, and it is the one edited then. A forward has one
	// target, so nothing is to choose: the plus adds the hop.
	await wayMap(page).getByRole('button', { name: 'Add after hop 1', exact: true }).click();
	await expect(wayMap(page).locator('[data-gap-offers]')).toHaveCount(0);
	await expect(hops).toHaveCount(2);
	await expect(hops.nth(1)).toHaveAttribute('aria-current', 'true');
	await expect(hops.nth(1)).toContainText('not filled in');
	await expect(panel.getByRole('heading')).toHaveText('Hop 1 · exit node');
	await expect(urls).toHaveCount(1);
	await expect(urls).toBeFocused();
	await urls.fill('socks5://exit.example:1080');
	// A hop is picked on the map to be edited beside it.
	await hops.nth(0).click();
	await expect(panel).toBeFocused();
	await expect(panel.getByRole('heading')).toHaveText('Hop 2 · dialed from this machine');
	await expect(urls).toHaveValue('ssh://ops@entry.example:22');
	await panel.getByRole('button', { name: 'Add URL' }).click();
	await expect(urls.nth(1)).toBeFocused();
	await urls.nth(1).fill('ssh://ops@entry-2.example:22');
	await expect(hops).toHaveText([/entry\.example\s*ssh \+1/, /exit\.example\s*socks5/]);
	expect(await exitLine(page)).toBe(
		'This machine Hop 2 · dialed from this machine entry.example ssh +1 Hop 1 · exit node exit.example socks5 Target 127.0.0.1:5432'
	);
	expect(await chainStages(page)).toEqual([
		'Clients 0.0.0.0:18099',
		'Hop 1 · binds the port · dialed from this machine ssh://edge.example:22',
		'This machine',
		'Hop 2 · entry node · dialed from this machine ssh://entry.example:22 ssh://entry-2.example:22',
		'Hop 1 · exit node socks5://exit.example:1080',
		'Target 127.0.0.1:5432'
	]);
	// The tooltip is the full URL with its userinfo masked; the visible text is scheme://host:port.
	await hover(page, page.getByRole('list', { name: 'Chain' }).getByText('ssh://entry.example:22'));
	await expect(page.locator('#tooltip')).toHaveText('ssh://xxxxx@entry.example:22');
	// A hop on the map says what it is of the chain.
	await hover(page, hops.nth(1));
	await expect(page.locator('#tooltip')).toHaveText('Hop 1 · exit node');

	// The exit node moves before the other, and is the hop this machine dials.
	await hops.nth(1).click();
	await expect(panel.getByRole('button', { name: 'Move later' })).toBeDisabled();
	await panel.getByRole('button', { name: 'Move earlier' }).click();
	await expect(hops).toHaveText([/exit\.example\s*socks5/, /entry\.example\s*ssh \+1/]);
	await expect(hops.nth(0)).toHaveAttribute('aria-current', 'true');
	await expect(panel.getByRole('heading')).toHaveText('Hop 2 · dialed from this machine');
	await expect(panel.getByRole('button', { name: 'Move later' })).toBeFocused();
	await hops.nth(1).click();
	await panel.getByRole('button', { name: 'Remove' }).first().click();
	await expect(urls).toHaveCount(1);
	await expect(hops.nth(1)).toHaveText(/entry-2\.example\s*ssh\s*$/);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.writes[0].body).toMatchObject({
		forward: {
			host: '127.0.0.1',
			port: 5432,
			way: [{ lb: ['ssh://ops@entry-2.example:22'] }, { lb: ['socks5://exit.example:1080'] }]
		}
	});
	// Without the hop that was edited, the one left is.
	await panel.getByRole('button', { name: 'Delete hop' }).click();
	await expect(hops).toHaveText([/exit\.example\s*socks5/]);
	await expect(panel.getByRole('heading')).toHaveText(
		'Hop 1 · exit node · dialed from this machine'
	);
	await expect(urls).toHaveValue('socks5://exit.example:1080');
});

test('listen and exit headings are spaced below the preceding separators', async ({ page }) => {
	await page.goto('/?lang=zh#/rules/lab');
	await expect(heading(page)).toHaveText('lab');
	for (const width of [1280, 390]) {
		await page.setViewportSize({ width, height: 844 });
		for (const [name, label] of [
			['listen', '入口'],
			['exit', '出口链路']
		]) {
			const section = page.getByRole('group', { name: label, exact: true });
			const gap = await section.evaluate((element) => {
				const title = element.querySelector(':scope > legend')!.getBoundingClientRect();
				const previous = element.previousElementSibling!.getBoundingClientRect();
				return title.top - previous.bottom;
			});
			expect(gap, `${name} heading gap at ${width}px`).toBeGreaterThanOrEqual(20);
			await section.locator(':scope > legend').scrollIntoViewIfNeeded();
			await shoot(page, `section-heading-${width}-${name}`);
		}
	}
});
