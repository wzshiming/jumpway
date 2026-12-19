import { expect, test } from './fixtures/test.ts';
import { toast } from './helpers/settings.ts';

// The nodes page, under the rules, in real Chrome against the stateful mock: servers and groups of
// them by name, the hosts of the SSH config, and a hop of a rule that names one.

const nodesForm = (page: import('@playwright/test').Page) =>
	page.getByRole('form', { name: 'Nodes', exact: true });

test('#/nodes, under the rules, adds a server and a group of it and an SSH host, which a hop then names', async ({
	page,
	api
}) => {
	api.nodes.ssh_nodes = [{ name: 'lab', url: 'ssh://ops@lab.example:22' }];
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
	await hk.getByRole('textbox', { name: 'Proxy URL' }).fill('socks5://hk.example:1080');

	// The SSH config is turned on: its hosts can be members once saved.
	await form.getByRole('switch', { name: 'Load the hosts of the SSH config as nodes' }).check();
	await expect(form.locator('[data-nodes-ssh-state]')).toHaveText('Save to load the hosts.');

	await form.getByRole('button', { name: 'Add group' }).click();
	const group = form.locator('li[data-node]').nth(1);
	await page.keyboard.type('overseas');
	// Without a member it does not save.
	await page.keyboard.press('ControlOrMeta+s');
	await expect(group.getByText('Choose a node at least.')).toBeVisible();
	await group.getByRole('button', { name: 'Nodes of the group', exact: true }).click();
	await group.getByRole('checkbox', { name: /^hk/ }).check();
	await page.keyboard.press('Escape');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
	expect(api.writes.at(-1)).toEqual({
		method: 'PUT',
		path: '/apis/configs/nodes',
		body: {
			nodes: [
				{ name: 'hk', url: 'socks5://hk.example:1080' },
				{ name: 'overseas', nodes: ['hk'] }
			],
			ssh_config: { enabled: true }
		}
	});
	await expect(form.locator('[data-ssh-node="lab"]')).toContainText('@lab.example:22');

	// A hop of a rule names the group: the card tells what it stands for, and it saves as the name.
	await page.goto('/#/rules/office');
	const url = page
		.locator('#exit-panel')
		.getByRole('combobox', { name: /Proxy URL/ })
		.first();
	await url.fill('overseas');
	await expect(page.locator('#exit-panel [data-hop-node="known"]')).toContainText(
		'Group of hk · socks5://hk.example:1080'
	);
	await url.fill('nowhere');
	await expect(page.locator('#exit-panel [data-hop-node="unknown"]')).toBeVisible();
	await url.fill('lab');
	await expect(page.locator('#exit-panel [data-hop-node="known"]')).toContainText(
		'Node: ssh://xxxxx@lab.example:22'
	);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
	const saved = api.rules.find((rule) => rule.name === 'office')!;
	expect(JSON.stringify(saved.forward?.way)).toContain('"lab"');

	// The page tells the rules that name each node, and renaming a node renames it in their hops.
	await nav.getByRole('link', { name: 'Nodes' }).click();
	const lab = nodesForm(page).locator('[data-ssh-node="lab"]');
	await expect(lab.getByRole('link', { name: 'office' })).toBeVisible();
});
