import { routedRulesFixture, rulesFixture } from './fixtures/api.ts';
import { expect, test } from './fixtures/test.ts';
import { expectedFailure, toast, unsaved } from './helpers/settings.ts';

// The lists of the settings in real Chrome against the stateful mock: the lists with how they
// run, manual entries, a file or a URL in a format of its own, and what the routing rules keep.

const lists = (page: import('@playwright/test').Page) =>
	page.getByRole('form', { name: 'Lists', exact: true });

test('#/settings/lists shows every list with how it runs, and saves the manual entries typed into one', async ({
	page,
	api
}) => {
	await page.goto('/#/settings/lists');
	const form = lists(page);
	await expect(form).toHaveAccessibleDescription(
		/Downloads are kept in \/home\/demo\/\.jumpway\/cache\/lists\.$/
	);
	const cards = form.getByRole('listitem');
	await expect(cards).toHaveCount(2);
	const gfw = cards.nth(0);
	const mine = cards.nth(1);
	await expect(gfw.getByLabel('Name', { exact: true })).toHaveValue('gfw');
	await expect(gfw.getByRole('radio', { name: 'URL', exact: true })).toBeChecked();
	await expect(gfw.getByRole('textbox', { name: 'URL', exact: true })).toHaveValue(
		'https://lists.example/gfwlist.txt'
	);
	await expect(gfw.getByLabel('Format', { exact: true })).toHaveValue('autoproxy');
	await expect(gfw.getByLabel('Update', { exact: true })).toHaveValue('');
	await expect(gfw.getByLabel('Manual entries', { exact: true })).toHaveValue('extra.example');
	await expect(gfw.locator('[data-list-state]')).toHaveAttribute('data-list-state', 'ready');
	await expect(gfw.locator('[data-list-count]')).toHaveText('Entries: 4473');
	await expect(gfw.locator('[data-list-skipped]')).toHaveText('Not understood: 1');
	await expect(gfw.locator('[data-list-state]')).toContainText(/updated .+ ago/);

	await expect(mine.getByRole('radio', { name: 'Manual entries only' })).toBeChecked();
	await expect(mine.getByLabel('Manual entries', { exact: true })).toHaveValue(
		'example.com\nkeyword:ads\n10.0.0.0/8'
	);
	await expect(mine.locator('[data-list-state]')).toHaveAttribute('data-list-state', 'manual');
	await expect(mine.locator('[data-list-count]')).toHaveText('Entries: 3');
	// Manual entries alone have nothing to read again, and no file or URL to describe.
	await expect(mine.getByRole('button', { name: 'Update now' })).toHaveCount(0);
	await expect(mine.getByLabel('Format', { exact: true })).toHaveCount(0);
	await expect(mine.getByLabel('Manual entries', { exact: true })).toHaveAccessibleDescription(
		/full:example\.com that domain alone/
	);

	await mine
		.getByLabel('Manual entries', { exact: true })
		.fill('example.com\n  .example.org  \n\nregexp:^ads[0-9]*\\.\n192.0.2.1\n');
	await gfw.getByLabel('Manual entries', { exact: true }).fill('');
	await expect(unsaved(form)).toBeVisible();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
	expect(api.writes).toEqual([
		{
			method: 'PUT',
			path: '/apis/configs/lists',
			body: {
				gfw: { url: 'https://lists.example/gfwlist.txt', format: 'autoproxy' },
				mine: { entries: ['example.com', '.example.org', 'regexp:^ads[0-9]*\\.', '192.0.2.1'] }
			}
		}
	]);
});

test('a list is added with a file or a URL in its own format, and runs once saved', async ({
	page,
	api
}) => {
	api.lists = {};
	api.listStatus = [];
	await page.goto('/#/settings/lists');
	const form = lists(page);
	await expect(form.locator('[data-lists-empty]')).toContainText('No lists yet.');
	await form.getByRole('button', { name: 'Add list' }).click();
	const card = form.getByRole('listitem');
	const name = card.getByLabel('Name', { exact: true });
	await expect(name).toBeFocused();
	await expect(card.locator('[data-list-state]')).toHaveText('Runs once saved');

	// What the server would refuse is marked on its field, the first focused.
	await page.keyboard.press('ControlOrMeta+s');
	await expect(name).toHaveAccessibleDescription(/A list needs a name\./);
	await expect(name).toBeFocused();
	await expect(card.getByLabel('Manual entries', { exact: true })).toHaveAccessibleDescription(
		/needs at least one manual entry/
	);
	expect(api.writes).toEqual([]);
	await name.fill('My List');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(name).toHaveAccessibleDescription(/Use lower-case letters, digits/);
	await name.fill('geo');

	await card.getByRole('radio', { name: 'URL', exact: true }).check();
	const url = card.getByRole('textbox', { name: 'URL', exact: true });
	await url.fill('lists.example/geo.dat');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(url).toHaveAccessibleDescription(/Give an http:\/\/ or https:\/\/ URL\./);
	await url.fill('https://lists.example/geo.dat');
	await expect(url).not.toHaveAttribute('aria-invalid', 'true');

	// The formats are the server's, each with the options it takes.
	const format = card.getByLabel('Format', { exact: true });
	await expect(format).toHaveValue('text');
	expect(await format.locator('option').allTextContents()).toEqual([
		'Adblock Plus',
		'AutoProxy',
		'dat',
		'Plain text: domains and CIDRs'
	]);
	await expect(card.getByLabel('tag', { exact: true })).toHaveCount(0);
	await format.selectOption('dat');
	await card.getByLabel('tag', { exact: true }).fill(' cn, ads ');
	await card.getByLabel('Update', { exact: true }).selectOption({ label: 'Every 6 hours' });
	// The URL downloads directly unless a proxy rule carries it; a rule with a fixed target cannot.
	const download = card.getByLabel('Download through', { exact: true });
	await expect(download).toHaveValue('');
	const proxyRules = rulesFixture
		.filter((rule) => !(rule.forward.port ?? 0) && !rule.forward.virtual)
		.map((rule) => `Rule ${rule.name}`);
	expect(await download.locator('option').allTextContents()).toEqual([
		'Direct (honors HTTP(S)_PROXY)',
		...proxyRules
	]);
	const via = rulesFixture.find((rule) => !(rule.forward.port ?? 0) && !rule.forward.virtual)!;
	await download.selectOption(via.name);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.writes).toEqual([
		{
			method: 'PUT',
			path: '/apis/configs/lists',
			body: {
				geo: {
					url: 'https://lists.example/geo.dat',
					update_interval: '6h',
					download_rule: via.name,
					format: 'dat',
					options: { tag: ['cn', 'ads'] }
				}
			}
		}
	]);

	// Saved, it runs: its download shows, and it can be asked for again.
	await expect(card.locator('[data-list-state]')).toHaveAttribute('data-list-state', 'loading');
	await expect(card.getByRole('status')).toHaveText('Downloading…');
	const update = card.getByRole('button', { name: 'Update now' });
	await expect(update).toBeDisabled();
	api.listStatus = [{ name: 'geo', entries: 120, updated: new Date().toISOString() }];
	await expect(card.locator('[data-list-count]')).toHaveText('Entries: 120');
	await expect(update).toBeEnabled();
	await update.click();
	await expect(toast(page, 'Updating “geo”.')).toBeVisible();
	expect(api.writes.at(-1)).toEqual({
		method: 'POST',
		path: '/apis/configs/lists/geo/refresh',
		body: null
	});

	// A file is read as it is: no interval to choose, and nothing to download.
	await card.getByRole('radio', { name: 'File', exact: true }).check();
	await expect(card.getByLabel('Update', { exact: true })).toHaveCount(0);
	await expect(card.getByLabel('Download through', { exact: true })).toHaveCount(0);
	await card.getByLabel('File path', { exact: true }).fill('./lists/geo.dat');
	await card.getByLabel('Manual entries', { exact: true }).fill('extra.example');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.lists).toEqual({
		geo: {
			entries: ['extra.example'],
			file: './lists/geo.dat',
			format: 'dat',
			options: { tag: ['cn', 'ads'] }
		}
	});
});

test('a failed download is told with what the list still holds; a list the routing rules match by keeps its name and stays', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	api.rules = structuredClone([...rulesFixture, ...routedRulesFixture]);
	api.listStatus = [
		{
			name: 'gfw',
			entries: 4473,
			updated: '2026-12-18T08:00:00Z',
			error: 'unexpected status 404 Not Found for https://lists.example/gfwlist.txt'
		},
		{ name: 'mine', entries: 3 }
	];
	await page.goto('/#/settings/lists');
	const form = lists(page);
	const gfw = form.getByRole('listitem').nth(0);
	const mine = form.getByRole('listitem').nth(1);
	await expect(gfw.locator('[data-list-state]')).toHaveAttribute('data-list-state', 'failed');
	await expect(gfw.locator('[data-list-error]')).toHaveText(
		'Last update failed: unexpected status 404 Not Found for https://lists.example/gfwlist.txt'
	);
	await expect(gfw.locator('[data-list-count]')).toHaveText('Entries: 4473');

	// The rule home selects gfw: the list names the rule and opens it, where that is chosen.
	await expect(gfw.locator('[data-list-users]')).toHaveText(
		/^\s*Selected by\s+home\s+A list a rule selects keeps its name and cannot be deleted\.\s*$/
	);
	await expect(
		gfw.locator('[data-list-users]').getByRole('link', { name: 'home' })
	).toHaveAttribute('href', '#/rules/home');
	await expect(gfw.getByLabel('Name', { exact: true })).toHaveAttribute('readonly', '');
	await expect(gfw.getByRole('button', { name: 'Delete list' })).toBeDisabled();
	await expect(mine.locator('[data-list-users]')).toHaveCount(0);
	await expect(mine.getByLabel('Name', { exact: true })).not.toHaveAttribute('readonly', '');

	// What the server refuses stays in the form, with its reason.
	api.fail.set(
		'PUT /apis/configs/lists',
		'lists.mine: entries[0] "not a domain!" is no address, CIDR or domain'
	);
	await mine.getByLabel('Manual entries', { exact: true }).fill('not a domain!');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(form.getByRole('alert')).toContainText(
		'entries[0] "not a domain!" is no address, CIDR or domain'
	);
	await expect(unsaved(form)).toBeVisible();
	api.fail.clear();

	// A list no rule matches by is renamed or deleted freely.
	await mine.getByLabel('Name', { exact: true }).fill('blocked');
	await mine.getByLabel('Manual entries', { exact: true }).fill('ads.example');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(Object.keys(api.lists)).toEqual(['gfw', 'blocked']);
	await mine.getByRole('button', { name: 'Delete list' }).click();
	await expect(form.getByRole('listitem')).toHaveCount(1);
	await expect(form.getByRole('button', { name: 'Add list' })).toBeFocused();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(Object.keys(api.lists)).toEqual(['gfw']);
});

test('the lists follow the language', async ({ page }) => {
	await page.goto('/?lang=zh#/settings/lists');
	const form = page.getByRole('form', { name: '列表', exact: true });
	const gfw = form.getByRole('listitem').nth(0);
	await expect(gfw.getByLabel('手工条目', { exact: true })).toHaveValue('extra.example');
	await expect(gfw.getByLabel('格式', { exact: true }).locator('option:checked')).toHaveText(
		'AutoProxy'
	);
	await expect(gfw.locator('[data-list-count]')).toHaveText('4473 条');
	await expect(gfw.getByRole('button', { name: '立即更新' })).toBeVisible();
	await expect(form.getByRole('button', { name: '添加列表' })).toBeVisible();
});
