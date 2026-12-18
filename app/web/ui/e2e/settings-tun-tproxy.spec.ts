import { modesFixture } from './fixtures/api.ts';
import { expect, test } from './fixtures/test.ts';
import { showSection, tproxyForm, tunForm, unsaved, writes } from './helpers/settings.ts';

// The TUN and TPROXY settings and their explanations in real Chrome against the stateful mock.

test('TUN: the defaults of this machine load filled in; edits are saved alone and can be reset; a bad MTU is marked and focused, nothing is sent until fixed', async ({
	page,
	api
}) => {
	await page.goto('/#/settings');
	await showSection(page, 'tun');
	const form = tunForm(page);
	await expect(form).toHaveAccessibleDescription(/virtual network interface the TUN entry opens/);
	const mtu = form.getByLabel('MTU', { exact: true });
	await expect(form.getByLabel('Interface name', { exact: true })).toHaveValue('jumpway');
	await expect(mtu).toHaveValue('1500');
	await expect(form.getByLabel('Interface addresses', { exact: true })).toHaveValue(
		'198.18.0.1/30\nfd00:6a77:7761::1/64'
	);
	await expect(form.getByLabel('Rules', { exact: true })).toHaveValue(
		'pass->@reserved,@local,@no_proxy\ntcp\nudp'
	);
	await expect(form.getByLabel('Sets', { exact: true })).toHaveValue('');
	await expect(form.getByLabel('Route priority', { exact: true })).toHaveValue('');
	await expect(form.getByLabel('Network stack', { exact: true })).toHaveValue('gvisor');
	await expect(form.locator('[data-reset]')).toHaveCount(0);
	await expect(unsaved(form)).toHaveCount(0);

	await mtu.fill('9');
	await expect(unsaved(form)).toHaveCount(1);
	await expect(unsaved(tproxyForm(page))).toHaveCount(0);
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(mtu).toHaveAttribute('aria-invalid', 'true');
	await expect(mtu).toBeFocused();
	await expect(
		form.getByText('Enter a whole number from 1280 to 65535, or leave it empty.')
	).toBeVisible();
	expect(writes(api)).toEqual([]);

	await mtu.fill('1400');
	await form.getByLabel('Rules', { exact: true }).fill('pass->@office\nreject:quic\ntcp\nudp\n');
	await form.getByLabel('Sets', { exact: true }).fill('office = 10.8.0.0/16');
	await form.getByLabel('Network stack', { exact: true }).selectOption('mixed');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/tun']);
	expect(api.tun).toEqual({
		mtu: 1400,
		rules: ['pass->@office', 'reject:quic', 'tcp', 'udp'],
		sets: { office: ['10.8.0.0/16'] },
		stack: 'mixed'
	});

	// A saved change can be reset as well: the default comes back and is no longer stored.
	const reset = form.getByRole('button', { name: 'Reset MTU to its default' });
	await expect(reset).toHaveText('Reset');
	await reset.click();
	await expect(mtu).toHaveValue('1500');
	await expect(mtu).toBeFocused();
	await expect(reset).toHaveCount(0);
	await expect(unsaved(form)).toBeVisible();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.tun).toEqual({
		rules: ['pass->@office', 'reject:quic', 'tcp', 'udp'],
		sets: { office: ['10.8.0.0/16'] },
		stack: 'mixed'
	});
});

test('TPROXY: stored settings load; the default rules show and a set of the office can be passed; bad sets are refused; the form speaks Chinese', async ({
	page,
	api
}) => {
	api.tproxy = { backend: 'pf', sets: { office: ['10.8.0.0/16'] } };
	await page.goto('/#/settings');
	await showSection(page, 'tproxy');
	const form = tproxyForm(page);
	const rules = form.getByLabel('Rules', { exact: true });
	const sets = form.getByLabel('Sets', { exact: true });
	await expect(form.getByLabel('Backend', { exact: true })).toHaveValue('pf');
	await expect(rules).toHaveValue('udp->53\ntcp->53\npass->@reserved,@local,@no_proxy\ntcp\nudp');
	await expect(sets).toHaveValue('office = 10.8.0.0/16');

	await sets.fill('office 10.8.0.0/16');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(sets).toHaveAttribute('aria-invalid', 'true');
	await expect(sets).toBeFocused();
	expect(writes(api)).toEqual([]);

	await sets.fill('office = 10.8.0.0/16');
	await form.getByRole('button', { name: 'Reset Backend to its default' }).click();
	await expect(form.getByLabel('Backend', { exact: true })).toHaveValue('iptables');
	await rules.fill('udp->53\npass->@reserved,@local,@no_proxy,@office\ntcp\nudp');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/tproxy']);
	expect(api.tproxy).toEqual({
		rules: ['udp->53', 'pass->@reserved,@local,@no_proxy,@office', 'tcp', 'udp'],
		sets: { office: ['10.8.0.0/16'] }
	});

	await page.goto('/?lang=zh#/settings');
	await showSection(page, 'tproxy');
	const zh = tproxyForm(page);
	await expect(zh.getByLabel('后端', { exact: true }).locator('option:checked')).toHaveText(
		'iptables（Linux）'
	);
	await expect(zh.getByLabel('规则', { exact: true })).toHaveValue(
		'udp->53\npass->@reserved,@local,@no_proxy,@office\ntcp\nudp'
	);
	await showSection(page, 'tun');
	await expect(tunForm(page).getByLabel('网卡名称', { exact: true })).toHaveValue('jumpway');
});

test('TUN and TPROXY: with one IP family kept, the previews say the other is refused', async ({
	page,
	api
}) => {
	api.ip = { disable_ipv6: true };
	await page.goto('/#/settings');
	await showSection(page, 'tun');
	const tun = page.getByRole('region', { name: 'Generated routes' });
	await tun.getByRole('button', { name: 'Explain' }).click();
	await expect(tun.locator('[data-explain-family-refused]')).toHaveText(
		'Before any rule, JumpWay refuses every captured IPv6 connection and UDP flow at once, all but DNS (port 53), as the IP settings keep IPv4 alone; DNS answers lose the IPv6 addresses.'
	);
	await showSection(page, 'tproxy');
	const tproxy = page.getByRole('region', { name: 'Generated system rules' });
	await tproxy.getByRole('button', { name: 'Explain' }).click();
	await expect(tproxy.locator('[data-explain-family-refused="ipv4"]')).toContainText(
		'refuses every captured IPv6 connection'
	);
	expect(writes(api)).toEqual([]);
});

test('TUN and TPROXY: the routes and system rules the draft generates are explained without saving it', async ({
	page,
	api,
	failures
}) => {
	failures.allow = (entry) =>
		/http 400: .*\/apis\/configs\/tun\/explain$|status of 400/.test(entry);
	await page.goto('/#/settings');
	await showSection(page, 'tun');
	const tun = page.getByRole('region', { name: 'Generated routes' });
	await tunForm(page).getByLabel('Rules', { exact: true }).fill('pass->@reserved\ntcp\nudp');
	await tun.getByRole('button', { name: 'Explain' }).click();
	await expect(tun.getByRole('heading', { name: '39 routes' })).toBeVisible();
	// The rules JumpWay matches itself, in order, what each does and matches, then what no rule matches.
	const rows = tun.locator('[data-process-rule]');
	await expect(rows).toHaveCount(9);
	await expect(rows.nth(2)).toContainText('office=tcp->@office');
	await expect(rows.nth(2)).toContainText('Through the way');
	await expect(rows.nth(2)).toContainText('To @office');
	await expect(rows.nth(4)).toContainText('Reject');
	await expect(rows.nth(4)).toContainText('UDP · quic');
	await expect(rows.nth(4)).toContainText('Reads the first bytes');
	await expect(rows.nth(5)).toContainText('To *.example.com');
	await expect(rows.last()).toHaveText(/Anything else\s*Direct\s*No rule matches/);
	const sets = tun.locator('[data-process-sets]');
	await expect(sets).toContainText('@office');
	// Each network is an address with its tag, listed with commas.
	await expect(sets.locator('dd').first().locator('[data-match-value]')).toHaveText([
		'10.8.0.0/16',
		'192.0.2.10/32'
	]);
	await expect(sets.locator('dd').first()).toContainText(', ');
	await expect(sets).toContainText('@no_proxy');
	expect(api.explained).toEqual([
		{
			method: 'POST',
			path: '/apis/configs/tun/explain',
			body: { rules: ['pass->@reserved', 'tcp', 'udp'] }
		}
	]);
	expect(writes(api)).toEqual([]);
	await tunForm(page).getByLabel('Rules', { exact: true }).fill('tcp');
	await expect(tun.getByRole('status')).toHaveText(/The settings changed since/);

	await showSection(page, 'tproxy');
	const tproxy = page.getByRole('region', { name: 'Generated system rules' });
	await tproxyForm(page).getByLabel('Backend', { exact: true }).selectOption('nftables');
	await tproxy.getByRole('button', { name: 'Explain' }).click();
	await expect(tproxy.getByText('Backend: nftables')).toBeVisible();
	await expect(tproxy.getByText('Families: IPv4, IPv6')).toBeVisible();
	await expect(tproxy.locator('[data-explain-sockets]')).toContainText(
		'udp socket of the datagrams to port 53 on port 65003'
	);
	// One table, each rule once, the packet filter's step beside JumpWay's, alike for both families:
	// a rule the filter does alike for TCP and UDP is one entry, a rule by domain is JumpWay's alone.
	const rules = tproxy.locator('[data-explain-rule]');
	await expect(rules).toHaveCount(8);
	await expect(tproxy.locator('[data-explain-rules-families]')).toHaveCount(1);
	await expect(tproxy.locator('[data-explain-process]')).toHaveCount(0);
	const ruleNames = await rules.evaluateAll((rows) =>
		rows.map((row) => row.getAttribute('data-explain-rule'))
	);
	expect(ruleNames).toEqual([
		'udp->53',
		'tcp->53',
		'pass->@reserved,@no_proxy,@local',
		'reject:quic',
		'pass:tls->*.example.com',
		'tcp',
		'udp',
		''
	]);
	await expect(rules.nth(0).locator('[data-filter-action]')).toContainText('To JumpWay :65003');
	await expect(rules.nth(0).locator('[data-process-action]')).toHaveText('Through the way');
	await expect(rules.nth(2).locator('[data-filter-action]')).toContainText(/TCP\s+UDP\s+Direct/);
	await expect(rules.nth(2).locator('[data-process-action]')).toHaveText('Direct');
	await expect(rules.nth(4).locator('[data-filter-none]')).toHaveText('Not in the filter');
	await expect(rules.nth(4).locator('[data-process-action]')).toHaveText('Direct');
	// Its narrow networks, single no_proxy addresses and the small reserved blocks, are JumpWay's to pass.
	const narrow = rules.nth(2).locator('[data-system-narrow]');
	await expect(narrow).toContainText('6 narrower networks are passed by JumpWay');
	await expect(narrow.getByText('203.0.113.0/24', { exact: false })).toBeHidden();
	await narrow.locator('summary').click();
	await expect(narrow).toContainText('203.0.113.0/24');
	await expect(rules.nth(3)).toContainText('Matched here by address and port alone');
	await expect(tproxy.locator('[data-family-only]')).toHaveCount(0);
	// The sets are listed once, by family; a set chip shows its networks.
	const systemSets = tproxy.locator('[data-system-sets]');
	await expect(systemSets).toHaveCount(1);
	await expect(tproxy.locator('[data-process-sets]')).toHaveCount(0);
	await expect(systemSets.locator('[data-set-family="IPv4"]').first()).toContainText('10.0.0.0/8');
	await expect(systemSets.locator('[data-set-family="IPv6"]').first()).toContainText('fc00::/7');
	const setChip = rules.nth(2).locator('[data-match-set]').first();
	await setChip.scrollIntoViewIfNeeded();
	await page.waitForTimeout(100);
	await setChip.hover();
	await expect(page.locator('#tooltip')).toContainText('/');
	// The commands are folded, and shown one family at a time.
	const commands = tproxy.locator('[data-explain-commands]');
	await expect(commands.locator('[data-explain-system]').first()).toBeHidden();
	await commands.getByText('Commands the backend runs').click();
	await expect(commands.getByRole('tab', { name: 'IPv4' })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(commands.locator('[data-explain-system]').first()).toContainText(':TPROXY_OUTPUT');
	await expect(commands.getByRole('tabpanel')).toContainText('iptables-restore');
	await commands.getByRole('tab', { name: 'IPv4' }).press('ArrowRight');
	await expect(commands.getByRole('tab', { name: 'IPv6' })).toBeFocused();
	await expect(commands.getByRole('tabpanel')).toContainText('ip6tables-restore');
	expect(writes(api)).toEqual([]);

	api.fail.set(
		'POST /apis/configs/tun/explain',
		'tun.rules: no rule captures or rejects any traffic'
	);
	await showSection(page, 'tun');
	await tun.getByRole('button', { name: 'Explain again' }).click();
	await expect(tun.getByRole('alert')).toHaveText(
		'tun.rules: no rule captures or rejects any traffic'
	);
});

test('TUN and TPROXY: each checks the behaviors of its own fuse in its settings; the sidebar tells what that of the entry that is on does', async ({
	page,
	api
}) => {
	// TPROXY runs from office and is not up yet.
	api.status.modes = structuredClone(modesFixture);
	api.status.fuse = { block: { supported: true, blocking: true } };
	await page.goto('/#/settings');
	await showSection(page, 'tproxy');
	const form = tproxyForm(page);
	const block = form
		.getByRole('group', { name: 'Fuse', exact: true })
		.getByRole('checkbox', { name: 'Block traffic', exact: true });
	await expect(block).not.toBeChecked();
	await expect(page.locator('aside [data-fuse]')).toHaveCount(0);
	await block.check();
	await expect(unsaved(form)).toHaveCount(1);
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/tproxy']);
	expect(api.tproxy).toEqual({ fuse: { block: true } });

	// The status of the reload tells it on for TPROXY, which blocks while it is not up.
	api.status.modes!.tproxy.fuse = { block: true };
	await page.evaluate(() => window.dispatchEvent(new Event('focus')));
	await expect(page.locator('aside [data-fuse] [data-state]')).toHaveText('Blocking');

	// The TUN has its own, off.
	await showSection(page, 'tun');
	await expect(
		tunForm(page)
			.getByRole('group', { name: 'Fuse', exact: true })
			.getByRole('checkbox', { name: 'Block traffic', exact: true })
	).not.toBeChecked();
});
