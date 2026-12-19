import type { Lists } from '../src/lib/types.ts';
import { routedRulesFixture, rulesFixture } from './fixtures/api.ts';
import { confirmDialog } from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';
import { expectedFailure, toast, unsaved } from './helpers/settings.ts';

// The lists page, under the rules, in real Chrome against the stateful mock: the lists with how
// each of their files and URLs runs, manual entries, sources in a format of their own or told by
// their content, and what the routing rules keep.

const lists = (page: import('@playwright/test').Page) =>
	page.getByRole('form', { name: 'Lists', exact: true });
const cardsOf = (form: import('@playwright/test').Locator) => form.locator('[data-list]');
const sourcesOf = (card: import('@playwright/test').Locator) => card.locator('[data-source]');

test('#/lists, under the rules, shows every list with each source and how it runs, and saves the manual entries typed into one', async ({
	page,
	api
}) => {
	await page.goto('/#/lists');
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Lists');
	// Under the rules in the sidebar, no longer among the settings.
	const nav = page.getByRole('navigation', { name: 'Navigation' });
	await expect(nav.getByRole('link', { name: 'Lists' })).toHaveAttribute('aria-current', 'page');
	await expect(nav.locator('a[href="#/settings/lists"]')).toHaveCount(0);
	const form = lists(page);
	await expect(form).toHaveAccessibleDescription(
		/Downloads are kept in \/home\/demo\/\.jumpway\/cache\/lists\.$/
	);
	const cards = cardsOf(form);
	await expect(cards).toHaveCount(2);
	const gfw = cards.nth(0);
	const mine = cards.nth(1);
	await expect(gfw.getByLabel('Name', { exact: true })).toHaveValue('gfw');
	await expect(gfw.locator('[data-list-count]')).toHaveText('Entries: 4475');
	const [download, file] = [sourcesOf(gfw).nth(0), sourcesOf(gfw).nth(1)];
	await expect(sourcesOf(gfw)).toHaveCount(2);
	await expect(download.getByRole('radio', { name: 'URL', exact: true })).toBeChecked();
	await expect(download.getByRole('textbox', { name: 'URL', exact: true })).toHaveValue(
		'https://lists.example/gfwlist.txt'
	);
	await expect(download.getByLabel('Format', { exact: true })).toHaveValue('autoproxy');
	await expect(download.getByLabel('Update', { exact: true })).toHaveValue('');
	await expect(download.locator('[data-source-state]')).toHaveAttribute(
		'data-source-state',
		'ready'
	);
	await expect(download.locator('[data-source-count]')).toHaveText('Entries: 4472');
	await expect(download.locator('[data-source-ignored]')).toHaveText(
		'Ignored, not about connections: 2'
	);
	await expect(download.locator('[data-source-skipped]')).toHaveText('Not understood: 1');
	// A source that names its format is not told it again.
	await expect(download.locator('[data-source-format]')).toHaveCount(0);
	await expect(download.locator('[data-source-state]')).toContainText(/updated .+ ago/);
	// A file saved to have its format told by its content has the format told saved as its own by
	// the server, which the form takes: it is no edit.
	await expect(file.getByRole('radio', { name: 'File', exact: true })).toBeChecked();
	await expect(file.getByLabel('File path', { exact: true })).toHaveValue('./lists/more.txt');
	await expect(file.getByLabel('Format', { exact: true })).toHaveValue('text');
	await expect(file.locator('[data-source-format]')).toHaveCount(0);
	expect(api.lists[0].sources?.[1]).toEqual({ file: './lists/more.txt', format: 'text' });
	await expect(unsaved(form)).toHaveCount(0);
	await expect(file.locator('[data-source-count]')).toHaveText('Entries: 2');
	await expect(file.getByRole('textbox', { name: 'URL', exact: true })).toHaveCount(0);
	await expect(file.getByLabel('Update', { exact: true })).toHaveCount(0);
	await expect(gfw.getByLabel('Manual entries', { exact: true })).toHaveValue('extra.example');

	await expect(sourcesOf(mine)).toHaveCount(0);
	await expect(mine.getByLabel('Manual entries', { exact: true })).toHaveValue(
		'example.com\nkeyword:ads\n10.0.0.0/8'
	);
	await expect(mine.locator('[data-list-count]')).toHaveText('Entries: 3');
	// Manual entries alone have nothing to read again.
	await expect(mine.getByRole('button', { name: 'Update now' })).toHaveCount(0);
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
			body: [
				{
					name: 'gfw',
					sources: [
						{ url: 'https://lists.example/gfwlist.txt', format: 'autoproxy' },
						{ file: './lists/more.txt', format: 'text' }
					]
				},
				{
					name: 'mine',
					entries: ['example.com', '.example.org', 'regexp:^ads[0-9]*\\.', '192.0.2.1']
				}
			]
		}
	]);
	// Put back to auto, the format is told again, and saved again in its place.
	await file.getByLabel('Format', { exact: true }).selectOption('auto');
	await page.keyboard.press('ControlOrMeta+s');
	await expect.poll(() => api.writes.length).toBe(2);
	expect((api.writes[1].body as Lists)[0].sources?.[1]).toEqual({ file: './lists/more.txt' });
	await expect(file.getByLabel('Format', { exact: true })).toHaveValue('text');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.lists[0].sources?.[1]).toEqual({ file: './lists/more.txt', format: 'text' });
	// As many times as it is put back.
	for (let time = 3; time <= 5; time++) {
		await file.getByLabel('Format', { exact: true }).selectOption('auto');
		await page.keyboard.press('ControlOrMeta+s');
		await expect.poll(() => api.writes.length).toBe(time);
		await expect(file.getByLabel('Format', { exact: true })).toHaveValue('text');
		await expect(unsaved(form)).toHaveCount(0);
	}

	// The address the lists had among the settings opens them here.
	await page.goto('/#/settings/lists');
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Lists');
	await expect(cardsOf(lists(page))).toHaveCount(2);
});

test('a list gathers several files and URLs, each in its own format or told by its content, and runs once saved', async ({
	page,
	api
}) => {
	api.lists = [];
	api.listStatus = [];
	await page.goto('/#/lists');
	const form = lists(page);
	await expect(form.locator('[data-lists-empty]')).toContainText('No lists yet.');
	await form.getByRole('button', { name: 'Add list' }).click();
	const card = cardsOf(form);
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

	// A source added is a URL, focused.
	await card.getByRole('button', { name: 'Add a file or URL' }).click();
	const first = sourcesOf(card).nth(0);
	const url = first.getByRole('textbox', { name: 'URL', exact: true });
	await expect(url).toBeFocused();
	await url.fill('lists.example/geo.dat');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(url).toHaveAccessibleDescription(/Give an http:\/\/ or https:\/\/ URL\./);
	await url.fill('https://lists.example/geo.dat');
	await expect(url).not.toHaveAttribute('aria-invalid', 'true');

	// The formats are the server's, auto-detection first, each with the options it takes.
	const format = first.getByLabel('Format', { exact: true });
	await expect(format).toHaveValue('auto');
	expect(await format.locator('option').allTextContents()).toEqual([
		'Auto-detect',
		'Adblock Plus',
		'AutoProxy',
		'dat',
		'Plain text'
	]);
	// Auto-detection takes the options of the formats it may tell.
	await expect(first.getByLabel('tag', { exact: true })).toBeVisible();
	await format.selectOption('abp');
	await expect(first.getByLabel('tag', { exact: true })).toHaveCount(0);
	await format.selectOption('dat');
	await first.getByLabel('tag', { exact: true }).fill(' cn, ads ');
	// It follows the defaults, none set here, unless it chooses otherwise.
	const interval = first.getByLabel('Update', { exact: true });
	await expect(interval.locator('option:checked')).toHaveText('Default (every day)');
	await interval.selectOption({ label: 'Every 6 hours' });
	const through = first.getByLabel('Download through', { exact: true });
	await expect(through).toHaveValue('');
	await expect(through.locator('option:checked')).toHaveText('Default (directly)');
	await through.selectOption({ label: 'Through rule office' });

	// A second source: a file, read as it is, with no interval to choose.
	await card.getByRole('button', { name: 'Add a file or URL' }).click();
	const second = sourcesOf(card).nth(1);
	await second.getByRole('radio', { name: 'File', exact: true }).check();
	await expect(second.getByLabel('Update', { exact: true })).toHaveCount(0);
	await expect(second.getByLabel('Download through', { exact: true })).toHaveCount(0);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(second.getByLabel('File path', { exact: true })).toHaveAccessibleDescription(
		/Give the path of the file\./
	);
	await second.getByLabel('File path', { exact: true }).fill('./lists/more.txt');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
	expect(api.writes).toEqual([
		{
			method: 'PUT',
			path: '/apis/configs/lists',
			body: [
				{
					name: 'geo',
					sources: [
						{
							url: 'https://lists.example/geo.dat',
							update_interval: '6h',
							download_rule: 'office',
							format: 'dat',
							options: { tag: ['cn', 'ads'] }
						},
						{ file: './lists/more.txt' }
					]
				}
			]
		}
	]);

	// Saved, it runs: the file is read at once, and the format its content told is saved in place
	// of auto, which the form takes; the download of its URL shows, and it can be asked for again.
	await expect(second.getByLabel('Format', { exact: true })).toHaveValue('text');
	await expect(unsaved(form)).toHaveCount(0);
	await expect(first.locator('[data-source-state]')).toHaveAttribute(
		'data-source-state',
		'loading'
	);
	await expect(first.getByRole('status')).toHaveText('Downloading…');
	await expect(second.locator('[data-source-state]')).toHaveAttribute('data-source-state', 'ready');
	const update = card.getByRole('button', { name: 'Update now' });
	await expect(update).toBeDisabled();
	const now = new Date().toISOString();
	api.listStatus = [
		{
			name: 'geo',
			entries: 125,
			sources: [
				{ entries: 120, format: 'dat', updated: now },
				{ entries: 5, format: 'text', updated: now }
			]
		}
	];
	await expect(card.locator('[data-list-count]')).toHaveText('Entries: 125');
	await expect(first.locator('[data-source-count]')).toHaveText('Entries: 120');
	// The download names its format: it keeps it.
	await expect(first.getByLabel('Format', { exact: true })).toHaveValue('dat');
	await expect(update).toBeEnabled();
	await update.click();
	await expect(toast(page, 'Updating “geo”.')).toBeVisible();
	expect(api.writes.at(-1)).toEqual({
		method: 'POST',
		path: '/apis/configs/lists/geo/refresh',
		body: null
	});

	// Removing a source keeps the other with its state, and the button that adds one takes the focus.
	await first.getByRole('button', { name: 'Remove source 1' }).click();
	await expect(sourcesOf(card)).toHaveCount(1);
	await expect(card.getByRole('button', { name: 'Add a file or URL' })).toBeFocused();
	await expect(sourcesOf(card).nth(0).getByLabel('File path', { exact: true })).toHaveValue(
		'./lists/more.txt'
	);
	await expect(sourcesOf(card).nth(0).locator('[data-source-count]')).toHaveText('Entries: 5');
	await card.getByLabel('Manual entries', { exact: true }).fill('extra.example');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.lists).toEqual([
		{
			name: 'geo',
			entries: ['extra.example'],
			sources: [{ file: './lists/more.txt', format: 'text' }]
		}
	]);
});

test('a URL follows the defaults unless it chooses its own interval, or to download directly or through a rule of its own', async ({
	page,
	api
}) => {
	api.defaultSettings = { download_rule: 'office', update_interval: '12h' };
	await page.goto('/#/lists');
	const form = lists(page);
	const gfw = cardsOf(form).nth(0);
	const [download, file] = [sourcesOf(gfw).nth(0), sourcesOf(gfw).nth(1)];
	const update = download.getByLabel('Update', { exact: true });
	await expect(update).toHaveValue('');
	await expect(update.locator('option:checked')).toHaveText('Default (every 12 hours)');
	// A day can still be chosen, whatever the default.
	expect(await update.locator('option').allTextContents()).toEqual([
		'Default (every 12 hours)',
		'Every hour',
		'Every 6 hours',
		'Every 12 hours',
		'Every day',
		'Every 3 days',
		'Weekly'
	]);
	const through = download.getByLabel('Download through', { exact: true });
	await expect(through).toHaveValue('');
	await expect(through.locator('option:checked')).toHaveText('Default (through rule office)');
	await expect(through).toHaveAccessibleDescription(
		"Through a rule, its forward way with its routes carries the download, even if the rule is not running, and the traffic counts as the rule's. Directly honors HTTP(S)_PROXY. Default follows Settings › Defaults."
	);
	const offered = await through.locator('option').allTextContents();
	expect(offered.slice(0, 3)).toEqual([
		'Default (through rule office)',
		'Directly',
		'Through rule office'
	]);
	for (const forward of ['mirror', 'db-tunnel', 'lan-entry', 'orphan'])
		expect(offered).not.toContain('Through rule ' + forward);
	// A file is read where it is: there is nothing to download.
	await expect(file.getByLabel('Download through', { exact: true })).toHaveCount(0);

	// The interval left on the default is not written: the source keeps following the defaults.
	await through.selectOption({ label: 'Directly' });
	await expect(unsaved(form)).toBeVisible();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.lists[0].sources?.[0]).toEqual({
		url: 'https://lists.example/gfwlist.txt',
		format: 'autoproxy',
		download_direct: true
	});

	// Read again, the choice stays; back to the default, the source names none.
	await page.reload();
	await expect(through.locator('option:checked')).toHaveText('Directly');
	await expect(update.locator('option:checked')).toHaveText('Default (every 12 hours)');
	await through.selectOption({ label: 'Default (through rule office)' });
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.lists[0].sources?.[0]).toEqual({
		url: 'https://lists.example/gfwlist.txt',
		format: 'autoproxy'
	});
});

test('a failed download is told with what the source still holds; a list the routing rules match by keeps its name and stays', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	api.rules = structuredClone([...rulesFixture, ...routedRulesFixture]);
	api.listStatus = [
		{
			name: 'gfw',
			entries: 4475,
			sources: [
				{
					entries: 4472,
					updated: '2026-12-18T08:00:00Z',
					error: 'unexpected status 404 Not Found for https://lists.example/gfwlist.txt'
				},
				{ entries: 2, updated: '2026-12-18T08:00:00Z' }
			]
		},
		{ name: 'mine', entries: 3 }
	];
	await page.goto('/#/lists');
	const form = lists(page);
	const gfw = cardsOf(form).nth(0);
	const mine = cardsOf(form).nth(1);
	const download = sourcesOf(gfw).nth(0);
	await expect(download.locator('[data-source-state]')).toHaveAttribute(
		'data-source-state',
		'failed'
	);
	await expect(download.locator('[data-source-error]')).toHaveText(
		'Last update failed: unexpected status 404 Not Found for https://lists.example/gfwlist.txt'
	);
	await expect(download.locator('[data-source-count]')).toHaveText('Entries: 4472');
	await expect(gfw.locator('[data-list-count]')).toHaveText('Entries: 4475');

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
	expect(api.lists.map((list) => list.name)).toEqual(['gfw', 'blocked']);
	await mine.getByRole('button', { name: 'Delete list' }).click();
	await expect(cardsOf(form)).toHaveCount(1);
	await expect(form.getByRole('button', { name: 'Add list' })).toBeFocused();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.lists.map((list) => list.name)).toEqual(['gfw']);
});

test('unsaved edits of the lists are kept by asking before leaving the page', async ({ page }) => {
	await page.goto('/#/lists');
	const form = lists(page);
	const entries = cardsOf(form).nth(1).getByLabel('Manual entries', { exact: true });
	await entries.fill('changed.example');
	await expect(unsaved(form)).toBeVisible();
	await page
		.getByRole('navigation', { name: 'Navigation' })
		.getByRole('link', { name: 'Rules' })
		.click();
	await expect(confirmDialog(page)).toContainText('Discard unsaved changes?');
	await confirmDialog(page).getByRole('button', { name: 'Cancel' }).click();
	await expect(page).toHaveURL(/#\/lists$/);
	await expect(entries).toHaveValue('changed.example');
});

test('the lists follow the language', async ({ page }) => {
	await page.goto('/?lang=zh#/lists');
	const form = page.getByRole('form', { name: '列表', exact: true });
	const gfw = cardsOf(form).nth(0);
	await expect(gfw.getByLabel('手工条目', { exact: true })).toHaveValue('extra.example');
	const [download, file] = [sourcesOf(gfw).nth(0), sourcesOf(gfw).nth(1)];
	await expect(download.getByLabel('格式', { exact: true }).locator('option:checked')).toHaveText(
		'AutoProxy'
	);
	await expect(file.getByLabel('格式', { exact: true }).locator('option:checked')).toHaveText(
		'纯文本'
	);
	await expect(gfw.locator('[data-list-count]')).toHaveText('4475 条');
	await expect(gfw.getByRole('button', { name: '立即更新' })).toBeVisible();
	await expect(gfw.getByRole('button', { name: '添加文件或 URL' })).toBeVisible();
	await expect(form.getByRole('button', { name: '添加列表' })).toBeVisible();
});
