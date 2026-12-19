import { expect, test } from './fixtures/test.ts';
import { toast } from './helpers/settings.ts';

// The nodes page, under the rules, in real Chrome against the stateful mock: proxy servers by name,
// a node that takes in others, the hosts of the SSH config, and a hop of a rule that names one.

const nodesForm = (page: import('@playwright/test').Page) =>
	page.getByRole('form', { name: 'Nodes', exact: true });

test('#/nodes, under the rules, adds a server and a node that takes it in with an SSH host, which a hop then names', async ({
	page,
	api
}) => {
	api.nodes.ssh_nodes = [{ name: 'lab', entries: ['ssh://ops@lab.example:22'] }];
	await page.goto('/#/nodes');
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Nodes');
	const nav = page.getByRole('navigation', { name: 'Navigation' });
	await expect(nav.getByRole('link', { name: 'Nodes' })).toHaveAttribute('aria-current', 'page');
	const form = nodesForm(page);
	await expect(form.locator('[data-nodes-empty]')).toBeVisible();

	await form.getByRole('button', { name: 'Add node' }).click();
	const hk = form.locator('li').nth(0);
	await expect(hk.getByLabel('Name', { exact: true })).toBeFocused();
	await page.keyboard.type('hk');
	// The entries are edited as the URLs of a hop are: a combobox per row.
	await hk.getByRole('combobox', { name: /Proxy URL/ }).fill('socks5://hk.example:1080');

	// The SSH config is turned on: its hosts can be named once saved.
	await form.getByRole('switch', { name: 'Load the hosts of the SSH config as nodes' }).check();
	await expect(form.locator('[data-nodes-ssh-state]')).toHaveText('Save to load the hosts.');

	// No kind to choose: a second node, as the first, takes in the first by name.
	await form.getByRole('button', { name: 'Add node' }).click();
	const overseas = form.locator('li[data-node]').nth(1);
	await page.keyboard.type('overseas');
	const rows = overseas.getByRole('combobox', { name: /Proxy URL/ });
	// Without an entry it does not save, nor with a row that names no node.
	await page.keyboard.press('ControlOrMeta+s');
	await expect(overseas.locator('[data-proxy-entries] .text-danger')).toBeVisible();
	await rows.first().fill('nowhere');
	await expect(overseas.locator('[data-hop-node="unknown"]')).toBeVisible();
	await rows.first().fill('socks5://sg.example:1080');
	await overseas.getByRole('button', { name: 'Add URL' }).click();
	await expect(rows.nth(1)).toBeFocused();
	// The nodes it can take in are offered as it is typed: hk and the SSH host, not overseas itself.
	const offered = await overseas
		.locator('datalist option')
		.evaluateAll((options) => options.map((option) => (option as HTMLOptionElement).value));
	expect(offered).toEqual(['hk', 'lab']);
	await page.keyboard.type('hk');
	await expect(overseas.locator('[data-hop-node="known"]')).toHaveText(
		'Node: socks5://hk.example:1080'
	);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
	expect(api.writes.at(-1)).toEqual({
		method: 'PUT',
		path: '/apis/configs/nodes',
		body: {
			nodes: [
				{ name: 'hk', entries: ['socks5://hk.example:1080'] },
				{ name: 'overseas', entries: ['socks5://sg.example:1080', 'hk'] }
			],
			ssh_config: { enabled: true }
		}
	});
	await expect(form.locator('[data-ssh-node="lab"]')).toContainText('@lab.example:22');

	// A hop of a rule names the node: the card tells what it stands for, and it saves as the name.
	await page.goto('/#/rules/office');
	const url = page
		.locator('#exit-panel')
		.getByRole('combobox', { name: /Proxy URL/ })
		.first();
	await url.fill('overseas');
	await expect(page.locator('#exit-panel [data-hop-node="known"]')).toContainText(
		'Node: socks5://sg.example:1080, socks5://hk.example:1080'
	);
	await url.fill('nowhere');
	await expect(page.locator('#exit-panel [data-hop-node="unknown"]')).toBeVisible();
	// The node can be chosen from the list its button opens, as well as typed.
	const choose = page.locator('#exit-panel').getByRole('button', { name: 'Choose a node' }).first();
	await choose.click();
	await expect(choose).toHaveAttribute('aria-expanded', 'true');
	const options = page.locator('#exit-panel').getByRole('option');
	await expect(options).toHaveText([/^hk/, /^overseas/, /^lab/]);
	await expect(options.first()).toBeFocused();
	await page.keyboard.press('End');
	await expect(options.last()).toBeFocused();
	await page.keyboard.press('Enter');
	await expect(url).toHaveValue('lab');
	await expect(url).toBeFocused();
	await expect(page.locator('#exit-panel [data-node-pick]')).toHaveCount(0);
	await expect(page.locator('#exit-panel [data-hop-node="known"]')).toContainText(
		'Node: ssh://xxxxx@lab.example:22'
	);
	// The toast of the nodes saved may still show: the rule saved is waited for instead.
	await page.keyboard.press('ControlOrMeta+s');
	await expect
		.poll(() => JSON.stringify(api.rules.find((rule) => rule.name === 'office')?.forward?.way))
		.toContain('"lab"');

	// The page tells the rules that name each node, and renaming a node renames it in their hops.
	await nav.getByRole('link', { name: 'Nodes' }).click();
	const lab = nodesForm(page).locator('[data-ssh-node="lab"]');
	await expect(lab.getByRole('link', { name: 'office' })).toBeVisible();
});
