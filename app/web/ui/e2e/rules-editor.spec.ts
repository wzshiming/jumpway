import {
	chainStages,
	exitEditor,
	heading,
	hover,
	LEGACY,
	shoot,
	unsaved
} from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';

// The rule editor in real Chrome against the stateful mock: mode switches, the hop editor with its
// chain, and the spacing of the listen and exit sections.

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
	await expect(page.locator('[data-chain-summary]')).toHaveText('this machine → db.internal:5432');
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

test('hops: add, add URLs, reorder and remove; ChainFlow lists exit hops last-dialed first', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/db-tunnel');
	const editor = exitEditor(page);
	await expect(editor.locator('li[id^="exit-hop-"]')).toHaveCount(0);
	expect(await chainStages(page)).toEqual([
		'Clients 0.0.0.0:18099',
		'Hop 1 · binds the port · dialed from this machine ssh://edge.example:22',
		'This machine',
		'Direct',
		'Target 127.0.0.1:5432'
	]);

	await editor.getByRole('button', { name: 'Add hop' }).click();
	const urls = editor.locator('input[id^="exit-url-"]');
	await expect(urls.nth(0)).toBeFocused();
	await urls.nth(0).fill('socks5://exit.example:1080');
	await editor.getByRole('button', { name: 'Add hop' }).click();
	await urls.nth(1).fill('ssh://ops@entry.example:22');
	await editor
		.locator('li[id^="exit-hop-"]')
		.nth(1)
		.getByRole('button', { name: 'Add URL' })
		.click();
	await expect(urls.nth(2)).toBeFocused();
	await urls.nth(2).fill('ssh://ops@entry-2.example:22');
	await expect(editor.locator('li[id^="exit-hop-"] h4')).toHaveText([
		'Hop 1 · exit node',
		'Hop 2 · dialed from this machine'
	]);
	await expect(page.locator('[data-chain-summary]')).toHaveText(
		'this machine → Hop 2 → Hop 1 → 127.0.0.1:5432'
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

	await editor.locator('li[id^="exit-hop-"]').nth(1).getByRole('button', { name: 'Up' }).click();
	await expect
		.poll(() =>
			urls.evaluateAll((inputs) => inputs.map((input) => (input as HTMLInputElement).value))
		)
		.toEqual([
			'ssh://ops@entry.example:22',
			'ssh://ops@entry-2.example:22',
			'socks5://exit.example:1080'
		]);
	await expect(
		editor.locator('li[id^="exit-hop-"]').nth(0).getByRole('button', { name: 'Down' })
	).toBeFocused();
	await editor
		.locator('li[id^="exit-hop-"]')
		.nth(0)
		.getByRole('button', { name: 'Remove' })
		.first()
		.click();
	await expect(urls).toHaveCount(2);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.writes[0].body).toMatchObject({
		forward: {
			host: '127.0.0.1',
			port: 5432,
			way: [{ lb: ['ssh://ops@entry-2.example:22'] }, { lb: ['socks5://exit.example:1080'] }]
		}
	});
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
