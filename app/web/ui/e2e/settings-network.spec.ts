import { noProxyFixture } from './fixtures/api.ts';
import { expect, test } from './fixtures/test.ts';
import {
	addressForm,
	bypassForm,
	dnsForm,
	fakeIPForm,
	expectedFailure,
	ipForm,
	showSection,
	toast,
	udpForm,
	unsaved,
	warning,
	writes
} from './helpers/settings.ts';

// The no-proxy, UDP, DNS, IP and IP location settings in real Chrome against the stateful mock.

test('#/settings/ip-location: IP location picks databases and an update interval, and the choice is saved', async ({
	page,
	api
}) => {
	await page.goto('/#/settings/ip-location');
	const form = page.getByRole('form', { name: 'IP location' });
	await expect(form.getByLabel('Country database', { exact: true })).toHaveValue(
		'sapics-geolite2-country'
	);
	await expect(form.getByLabel('AS database', { exact: true })).toHaveValue('sapics-origin-asn');
	await expect(form.getByLabel('Update interval', { exact: true })).toHaveValue('');
	await expect(form).toHaveAccessibleDescription(
		/ Stored in \/home\/alice\/\.jumpway\/cache\/iplocation-downloads$/
	);

	await expect(form.getByRole('status')).toHaveText('Databases ready');
	api.geoDatabase = { state: 'failed', error: 'Get "https://github.com/…": connection reset' };
	await expect(form.getByRole('status')).toHaveText(
		'The databases could not be read: Get "https://github.com/…": connection reset'
	);

	// Both directions of name resolution are on by default; that includes the proxy servers.
	const resolve = form.getByRole('switch', {
		name: 'Resolve domain names to IPs, and IPs to domain names, on this machine'
	});
	const proxies = form.getByRole('switch', { name: 'Resolve the domain names of proxy servers' });
	await expect(resolve).toBeChecked();
	await expect(resolve).toHaveAccessibleDescription(/not through the proxies/);
	await expect(proxies).toBeChecked();
	await expect(proxies).toBeDisabled();
	await expect(proxies).toHaveAccessibleDescription('Included in resolving all domain names.');
	await resolve.uncheck();
	await expect(proxies).toBeEnabled();
	await expect(proxies).toBeChecked();
	await proxies.uncheck();
	await form.getByLabel('AS database', { exact: true }).selectOption('iptoasn-ip2asn-asn');
	await form.getByLabel('Update interval', { exact: true }).selectOption({ label: 'Weekly' });
	// Only proxy rules can carry the download; fixed-target forwards are not offered.
	const download = form.getByLabel('Download through', { exact: true });
	await expect(download).toHaveValue('');
	await expect(download).toHaveAccessibleDescription(
		"Through a rule, its forward way with its routes carries the download, even if the rule is not running, and the traffic counts as the rule's. Directly honors HTTP(S)_PROXY. Default follows Settings › Defaults."
	);
	const offered = await download.locator('option').allTextContents();
	// The default follows the download rule of the defaults, none here.
	expect(offered.slice(0, 2)).toEqual(['Default (directly)', 'Directly']);
	expect(offered).toContain('Through rule office');
	for (const forward of ['mirror', 'db-tunnel', 'lan-entry', 'orphan'])
		expect(offered).not.toContain('Through rule ' + forward);
	await download.selectOption({ label: 'Through rule office' });
	await expect(unsaved(form)).toBeVisible();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.ipLocation).toEqual({
		asn_source: 'iptoasn-ip2asn-asn',
		update_interval: '168h',
		download_rule: 'office',
		resolve_proxy_hosts: false,
		resolve_domains: false
	});

	await form.getByRole('switch', { name: 'Show where public IP addresses are' }).uncheck();
	await expect(form.getByLabel('Country database', { exact: true })).toBeDisabled();
	await expect(resolve).toBeDisabled();
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.ipLocation).toEqual({
		disabled: true,
		asn_source: 'iptoasn-ip2asn-asn',
		update_interval: '168h',
		download_rule: 'office',
		resolve_proxy_hosts: false,
		resolve_domains: false
	});
	expect(writes(api)).toEqual(['PUT /apis/configs/ip-location', 'PUT /apis/configs/ip-location']);
});

test('#/settings/defaults: the defaults are saved, and the IP location and the hosts files that choose nothing of their own follow them', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	api.dns = {
		groups: [
			{
				name: 'main',
				servers: ['1.1.1.1'],
				hosts_files: [{ url: 'https://hosts.example/blocklist' }]
			}
		]
	};
	await page.goto('/#/settings/defaults');
	await expect(page.getByRole('heading', { level: 1 })).toHaveText('Defaults');
	const nav = page.getByRole('navigation', { name: 'Navigation' });
	await expect(nav.getByRole('link', { name: 'Defaults' })).toHaveAttribute('aria-current', 'page');
	const form = page.getByRole('form', { name: 'Defaults', exact: true });
	await expect(form).toHaveAccessibleDescription(/What the items left on Default follow\./);
	const rule = form.getByLabel('Download through', { exact: true });
	await expect(rule).toHaveValue('');
	await expect(rule).toHaveAccessibleDescription(
		/^Followed by the IP location databases, list-source URLs and DNS hosts-file URLs that choose no rule of their own\..* Directly honors HTTP\(S\)_PROXY\.$/
	);
	// Only proxy rules can carry the downloads; this is the default, which follows none.
	const offered = await rule.locator('option').allTextContents();
	expect(offered[0]).toBe('Directly');
	expect(offered).toContain('Through rule office');
	expect(offered.filter((label) => label.startsWith('Default'))).toEqual([]);
	for (const forward of ['mirror', 'db-tunnel', 'lan-entry', 'orphan'])
		expect(offered).not.toContain('Through rule ' + forward);
	const interval = form.getByLabel('Update interval', { exact: true });
	await expect(interval).toHaveValue('');
	await expect(interval).toHaveAccessibleDescription(
		/The IP location databases keep their own schedule\./
	);
	await expect(interval.locator('option')).toHaveText([
		'Every day',
		'Every hour',
		'Every 6 hours',
		'Every 12 hours',
		'Every 3 days',
		'Weekly'
	]);

	await rule.selectOption({ label: 'Through rule office' });
	await interval.selectOption({ label: 'Every 12 hours' });
	await expect(unsaved(form)).toBeVisible();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.defaultSettings).toEqual({ download_rule: 'office', update_interval: '12h' });
	expect(writes(api)).toEqual(['PUT /apis/configs/default-settings']);

	// What chooses nothing of its own shows the defaults it now follows, without a reload.
	await showSection(page, 'ip-location');
	const ipLocation = page.getByRole('form', { name: 'IP location' });
	await expect(
		ipLocation.getByLabel('Download through', { exact: true }).locator('option:checked')
	).toHaveText('Default (through rule office)');
	// The IP location databases keep their own schedule.
	await expect(
		ipLocation.getByLabel('Update interval', { exact: true }).locator('option:checked')
	).toHaveText("Follow each database's schedule");
	await showSection(page, 'dns');
	const hostsFile = dnsForm(page).locator('[data-hosts-files] [data-source]').nth(0);
	const through = hostsFile.getByLabel('Download through', { exact: true });
	await expect(through.locator('option:checked')).toHaveText('Default (through rule office)');
	await expect(
		hostsFile.getByLabel('Update', { exact: true }).locator('option:checked')
	).toHaveText('Default (every 12 hours)');
	// One can still download directly, whatever the default; the interval left on it is not written.
	await through.selectOption({ label: 'Directly' });
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(dnsForm(page))).toHaveCount(0);
	expect(api.dns.groups?.[0].hosts_files).toEqual([
		{ url: 'https://hosts.example/blocklist', download_direct: true }
	]);

	// A 400 names the field and keeps the draft.
	await showSection(page, 'defaults');
	api.rules = api.rules.filter((entry) => entry.name !== 'lab');
	await rule.selectOption({ label: 'Through rule lab' });
	await page.keyboard.press('ControlOrMeta+s');
	await expect(form.getByRole('alert')).toContainText('defaults.download_rule "lab" is not a rule');
	await expect(unsaved(form)).toBeVisible();
	expect(api.defaultSettings).toEqual({ download_rule: 'office', update_interval: '12h' });
	await rule.selectOption({ label: 'Through rule office' });
	await expect(unsaved(form)).toHaveCount(0);

	// In Chinese too.
	await page.goto('/?lang=zh#/settings/defaults');
	const zh = page.getByRole('form', { name: '默认设置', exact: true });
	await expect(zh.getByLabel('下载方式', { exact: true }).locator('option:checked')).toHaveText(
		'经由规则 office'
	);
	await expect(zh.getByLabel('更新周期', { exact: true }).locator('option:checked')).toHaveText(
		'每 12 小时'
	);
	await showSection(page, 'ip-location');
	await expect(
		page
			.getByRole('form', { name: 'IP 归属地' })
			.getByLabel('下载方式', { exact: true })
			.locator('option:checked')
	).toHaveText('默认（经由规则 office）');
	await showSection(page, 'dns');
	await expect(
		dnsForm(page)
			.locator('[data-hosts-files] [data-source]')
			.nth(0)
			.getByLabel('更新频率', { exact: true })
			.locator('option:checked')
	).toHaveText('默认（每 12 小时）');
});

test('no-proxy: a 400 keeps the draft; "saved, but" persists with a warning; a refused write is never reported saved', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	await page.goto('/#/settings');
	await showSection(page, 'no-proxy');
	const list = bypassForm(page).getByLabel('Hosts / CIDRs', { exact: true });
	await expect(list).toHaveValue(noProxyFixture.list!.join('\n'));
	api.fail.set('PUT /apis/configs/no-proxy', 'no_proxy.list[0] "bad host" is not a host or CIDR');
	await list.fill('bad host');
	await bypassForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(bypassForm(page).getByRole('alert')).toContainText(
		'"bad host" is not a host or CIDR'
	);
	await expect(unsaved(bypassForm(page))).toBeVisible();
	await expect(list).toHaveValue('bad host');
	await expect(toast(page, 'Saved and applied.')).toHaveCount(0);

	api.fail.set('PUT /apis/configs/no-proxy', 'saved, but reload failed: dns lookup timed out');
	await bypassForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(bypassForm(page))).toHaveCount(0);
	await expect(bypassForm(page).getByRole('alert')).toHaveCount(0);
	await expect(warning(page, 'saved, but reload failed: dns lookup timed out')).toBeVisible();
	expect(api.noProxy.list).toEqual(['bad host']);

	api.fail.clear();
	api.down.add('/apis/configs/no-proxy');
	await bypassForm(page)
		.getByLabel('From files or URLs', { exact: true })
		.fill('/etc/no_proxy.txt');
	await bypassForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(bypassForm(page).getByRole('alert')).toContainText(
		'The request did not complete. The change may or may not have been applied.'
	);
	await expect(unsaved(bypassForm(page))).toBeVisible();
	await expect(toast(page, 'Saved and applied.')).toHaveCount(0);
	// The refused attempt reached the mock but never became a write.
	expect(api.requests.filter((entry) => entry === 'PUT /apis/configs/no-proxy')).toHaveLength(3);
	expect(writes(api)).toHaveLength(2);
});

test('UDP: the defaults load filled in and are explained; edits are tracked and saved alone; an invalid idle is marked and focused, nothing is sent until fixed', async ({
	page,
	api
}) => {
	await page.goto('/#/settings');
	await showSection(page, 'udp');
	const form = udpForm(page);
	const mode = form.getByLabel('UDP mode', { exact: true });
	const nat = form.getByLabel('UDP NAT', { exact: true });
	const idle = form.getByLabel('UDP idle timeout (s)', { exact: true });
	await expect(mode.locator('option:checked')).toHaveText('Default');
	await expect(mode.locator('option')).toHaveText([
		'Default',
		'Through the exit chain',
		'Direct',
		'Block'
	]);
	await expect(nat.locator('option:checked')).toHaveText('Automatic');
	await expect(nat.locator('option')).toHaveText(['Automatic', 'Full cone', 'Symmetric']);
	await expect(idle).toHaveValue('60');
	await expect(form.locator('[data-reset]')).toHaveCount(0);
	await expect(form).toHaveAccessibleDescription(
		"For the UDP the TUN and TPROXY entries capture, whichever rule carries them, and, once a mode is set, every rule's SOCKS5 UDP ASSOCIATE."
	);
	// The explanations sit in tooltips beside the labels, not as text under the controls.
	await expect(mode).toHaveAccessibleDescription('');
	// Tooltips hide on scroll; scrolling the button into view first keeps the hover's tooltip.
	const help = form.getByRole('button', { name: 'About UDP mode' });
	await help.scrollIntoViewIfNeeded();
	await help.hover();
	await expect(page.locator('#tooltip')).toContainText('Block: dropped');
	await expect(page.locator('#tooltip')).toContainText('not through the exit chain');
	await expect(page.locator('#tooltip')).toContainText('follow the DNS settings');
	await expect(unsaved(form)).toHaveCount(0);

	// Keyboard order follows the layout; each label's help button sits just before its control.
	await mode.focus();
	for (const next of [nat, idle]) {
		await page.keyboard.press('Tab');
		await expect(page.locator(':focus')).toHaveAttribute('data-help', '');
		await page.keyboard.press('Tab');
		await expect(next).toBeFocused();
	}

	await mode.selectOption('block');
	await expect(unsaved(form)).toBeVisible();
	await expect(unsaved(dnsForm(page))).toHaveCount(0);
	await mode.selectOption('');
	await expect(unsaved(form)).toHaveCount(0);

	await mode.selectOption('proxy');
	await nat.selectOption('full-cone');
	await idle.fill('1.5');
	await mode.focus();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(idle).toBeFocused();
	await expect(idle).toHaveAttribute('aria-invalid', 'true');
	await expect(form.locator('#udp-idle-error')).toHaveText(
		'Enter a whole number of seconds from 0 to 4294967295.'
	);
	expect(api.writes).toEqual([]);

	await idle.fill(' 90 ');
	await expect(form.locator('#udp-idle-error')).toHaveCount(0);
	await expect(form.locator('[data-reset]')).toHaveText(['Reset', 'Reset', 'Reset']);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.writes).toEqual([
		{
			method: 'PUT',
			path: '/apis/configs/udp',
			body: { mode: 'proxy', nat: 'full-cone', idle: 90 }
		}
	]);
	expect(api.udp).toEqual({ mode: 'proxy', nat: 'full-cone', idle: 90 });
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
});

test('UDP: stored settings load and resetting them sends an empty object; the form speaks Chinese', async ({
	page,
	api
}) => {
	api.udp = { mode: 'direct', nat: 'symmetric', idle: 120 };
	await page.goto('/#/settings');
	await showSection(page, 'udp');
	const form = udpForm(page);
	await expect(form.getByLabel('UDP mode', { exact: true })).toHaveValue('direct');
	await expect(form.getByLabel('UDP NAT', { exact: true })).toHaveValue('symmetric');
	await expect(form.getByLabel('UDP idle timeout (s)', { exact: true })).toHaveValue('120');
	for (const label of ['UDP mode', 'UDP NAT', 'UDP idle timeout (s)']) {
		await form.getByRole('button', { name: `Reset ${label} to its default` }).click();
		await expect(form.getByLabel(label, { exact: true })).toBeFocused();
	}
	await expect(form.getByLabel('UDP idle timeout (s)', { exact: true })).toHaveValue('60');
	await expect(form.locator('[data-reset]')).toHaveCount(0);
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.udp).toEqual({});

	await page.goto('/?lang=zh#/settings');
	await showSection(page, 'udp');
	const zh = page.getByRole('form', { name: 'UDP', exact: true });
	await expect(zh.getByLabel('UDP 模式', { exact: true }).locator('option:checked')).toHaveText(
		'默认'
	);
	await expect(zh.getByLabel('UDP NAT 类型', { exact: true }).locator('option:checked')).toHaveText(
		'自动'
	);
	await expect(zh.getByLabel('UDP 空闲超时（秒）', { exact: true })).toHaveValue('60');
	await zh.getByLabel('UDP 空闲超时（秒）', { exact: true }).fill('30');
	await expect(zh.getByRole('button', { name: '将UDP 空闲超时（秒）恢复为默认值' })).toHaveText(
		'重置'
	);
});

test('DNS: an empty list says who answers; a DNS added is explained, tracked and saved alone, as the default once switched so; an invalid server or idle is marked and focused, nothing is sent until fixed', async ({
	page,
	api
}) => {
	await page.goto('/#/settings');
	await showSection(page, 'dns');
	const form = dnsForm(page);
	await expect(form.locator('[data-dns-groups-empty]')).toHaveText(
		'No DNS yet: TUN and TPROXY ask the server each query was sent to, and the rules leave their domains to their proxies.'
	);
	await expect(form).toHaveAccessibleDescription(
		'The DNS of JumpWay, by name, each with hosts of its own. TUN and TPROXY answer the DNS queries they capture by the one chosen on their page, or else by the default one, and a rule can resolve the domains it dials by any of them that has servers.'
	);
	await expect(unsaved(form)).toHaveCount(0);

	await form.getByRole('button', { name: 'Add DNS' }).click();
	const row = form.locator('[data-dns-group]');
	await expect(row).toHaveCount(1);
	const name = row.getByLabel('Name', { exact: true });
	const isDefault = row.getByRole('switch', { name: 'Default' });
	const servers = row.getByLabel('DNS servers', { exact: true });
	const via = row.getByLabel('Ask through', { exact: true });
	const idle = row.getByLabel('DNS timeout (s)', { exact: true });
	await expect(name).toBeFocused();
	await expect(unsaved(form)).toBeVisible();
	await expect(unsaved(addressForm(page))).toHaveCount(0);
	await expect(unsaved(bypassForm(page))).toHaveCount(0);
	await expect(isDefault).not.toBeChecked();
	await expect(servers).toHaveValue('');
	await expect(servers).toHaveAttribute(
		'placeholder',
		'The server each captured query was sent to'
	);
	await expect(via.locator('option:checked')).toHaveText('The rule that uses it');
	await expect(via.locator('option')).toHaveText([
		'The rule that uses it',
		'Direct (from this machine)',
		'Rule office',
		'Rule lab'
	]);
	await expect(idle).toHaveValue('');
	await expect(idle).toHaveAttribute('placeholder', '10');
	await expect(row.getByRole('button', { name: 'About DNS servers' })).toBeVisible();
	await expect(row.getByRole('button', { name: 'About Ask through' })).toBeVisible();

	// A UDP server is an IP: a name is asked over tcp:// or tls://.
	await name.fill('main');
	await servers.fill('tls://dns.google\ndns.example:53');
	await idle.fill('4294967296');
	await via.focus();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(servers).toBeFocused();
	await expect(servers).toHaveAttribute('aria-invalid', 'true');
	await expect(row.locator('[id$="-servers-error"]')).toHaveText(
		'Enter each server on its own line as IP[:port], udp://IP[:port], tcp://host[:port] or tls://host[:port], with an optional ?sni=name for TLS.'
	);
	await expect(idle).toHaveAttribute('aria-invalid', 'true');
	await expect(row.locator('[id$="-idle-error"]')).toHaveText(
		'Enter a whole number of seconds from 0 to 4294967295.'
	);
	expect(api.writes).toEqual([]);

	await servers.fill(' tls://1.1.1.1?sni=one.one.one.one \n[2606:4700::1111]:53\n');
	await via.selectOption({ label: 'Rule office' });
	await idle.fill('7');
	await isDefault.check();
	// A line of a hosts file reads as well as a domain and its addresses.
	await expect(row.getByRole('button', { name: 'About Hosts' })).toBeVisible();
	await row.getByLabel('Hosts', { exact: true }).fill('192.168.1.2 nas.lan\nnas.lan fd00::2');
	await row.getByLabel('System hosts file', { exact: true }).selectOption({ label: 'On' });
	// What the system hosts file holds shows as it turns on.
	const systemHosts = form.getByRole('region', { name: '/etc/hosts: 3 domains' });
	await expect(systemHosts.locator('[data-system-hosts-entries]')).toHaveText(
		'localhost 127.0.0.1 ::1\nip6-localhost ::1\nnas.lan 192.168.1.2'
	);
	await expect(systemHosts.getByRole('button', { name: 'Read again' })).toBeEnabled();
	await idle.focus();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	const want = {
		groups: [
			{
				name: 'main',
				default: true,
				servers: ['tls://1.1.1.1?sni=one.one.one.one', '[2606:4700::1111]:53'],
				rule: 'office',
				idle: 7,
				hosts: { 'nas.lan': ['192.168.1.2', 'fd00::2'] },
				system_hosts: true
			}
		]
	};
	expect(api.writes).toEqual([{ method: 'PUT', path: '/apis/configs/dns', body: want }]);
	expect(api.dns).toEqual(want);
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
});

test('Fake IP: a section of its own; on, its ranges and filter show the defaults, which are not saved; lists of its own are, and stay while off', async ({
	page,
	api
}) => {
	await page.goto('/#/settings');
	await showSection(page, 'fake-ip');
	const form = fakeIPForm(page);
	const enabled = form.getByLabel('Fake addresses', { exact: true });
	const ranges = form.getByLabel('Fake address ranges', { exact: true });
	const filter = form.getByLabel('Domains with real addresses', { exact: true });
	await expect(form).toHaveAccessibleDescription(
		'The fake addresses TUN and TPROXY answer the A and AAAA queries they capture with, whichever DNS they answer by. Fields left at the defaults are not saved.'
	);
	await expect(enabled.locator('option:checked')).toHaveText('Off (real addresses)');
	await expect(ranges).toHaveCount(0);

	await enabled.selectOption({ label: 'On' });
	await expect(ranges).toHaveValue('198.19.0.0/16\nfd00:6a77:7761:1::/64');
	await expect(filter).toHaveValue(/^\*\.home\.arpa\n/);
	await expect(unsaved(form)).toBeVisible();
	await expect(unsaved(dnsForm(page))).toHaveCount(0);
	await ranges.fill('10.200.0.0/16\n10.0.0.0/8');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(ranges).toBeFocused();
	await expect(form.locator('#fake-ip-ranges-error')).toHaveText(
		'Enter at most one range per IP family.'
	);
	expect(api.writes).toEqual([]);

	await ranges.fill('10.200.0.0/16');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.fakeIP).toEqual({ enabled: true, ranges: ['10.200.0.0/16'] });

	// Off, the lists of its own stay, and are saved.
	await enabled.selectOption({ label: 'Off (real addresses)' });
	await expect(ranges).toHaveValue('10.200.0.0/16');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.fakeIP).toEqual({ ranges: ['10.200.0.0/16'] });
	expect(api.writes.map((write) => write.path)).toEqual([
		'/apis/configs/fake-ip',
		'/apis/configs/fake-ip'
	]);
});

test('IP: the IP families select keeps one family by disabling the other, loads stored flags and speaks Chinese', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	api.ip = { disable_ipv6: true };
	await page.goto('/#/settings');
	await showSection(page, 'ip');
	const form = ipForm(page);
	const family = form.getByLabel('IP families', { exact: true });
	await expect(family.locator('option')).toHaveText([
		'IPv4 and IPv6',
		'IPv4 only (disable IPv6)',
		'IPv6 only (disable IPv4)'
	]);
	await expect(family.locator('option:checked')).toHaveText('IPv4 only (disable IPv6)');
	await expect(form.getByRole('button', { name: 'About IP families' })).toBeVisible();
	await expect(unsaved(form)).toHaveCount(0);

	await family.selectOption('ipv6');
	await expect(unsaved(form)).toBeVisible();
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.ip).toEqual({ disable_ipv4: true });
	expect(writes(api)).toEqual(['PUT /apis/configs/ip']);

	// DNS says it follows the saved IP families, linking back to them; a server of the family left
	// out is refused by the server, not here.
	await showSection(page, 'dns');
	const note = page.locator('[data-settings-panel="dns"] [data-family-note]');
	await expect(note).toHaveText('Only IPv6 is used here, following the IP settings.');
	const dns = dnsForm(page);
	await dns.getByRole('button', { name: 'Add DNS' }).click();
	await dns.getByLabel('Name', { exact: true }).fill('lan');
	await dns
		.getByLabel('Ask through', { exact: true })
		.selectOption({ label: 'Direct (from this machine)' });
	await dns.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(dns)).toHaveCount(0);
	expect(api.dns).toEqual({ groups: [{ name: 'lan', servers: [], direct: true }] });
	expect(api.ip).toEqual({ disable_ipv4: true });

	await note.getByRole('link', { name: 'IP settings' }).click();
	await expect(page).toHaveURL(/#\/settings\/ip$/);
	await expect(family).toBeEnabled();
	await family.selectOption('');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.ip).toEqual({});

	await page.goto('/?lang=zh#/settings');
	await showSection(page, 'ip');
	const zh = ipForm(page).getByLabel('IP 协议', { exact: true });
	await expect(zh.locator('option')).toHaveText([
		'IPv4 和 IPv6',
		'仅 IPv4（禁用 IPv6）',
		'仅 IPv6（禁用 IPv4）'
	]);
});

test('DNS: stored DNS load, removing them sends an empty object, a 400 keeps the draft, and the form speaks Chinese', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	// The one server of an earlier configuration, as the server reads it: asked over TCP, by the default DNS.
	api.dns = {
		groups: [
			{ name: 'default', default: true, servers: ['tcp://1.1.1.1:53'], direct: true, idle: 30 }
		]
	};
	await page.goto('/#/settings');
	await showSection(page, 'dns');
	const form = dnsForm(page);
	const row = form.locator('[data-dns-group="default"]');
	await expect(row.getByLabel('Name', { exact: true })).toHaveValue('default');
	await expect(row.getByRole('switch', { name: 'Default' })).toBeChecked();
	await expect(row.getByLabel('DNS servers', { exact: true })).toHaveValue('tcp://1.1.1.1:53');
	await expect(row.getByLabel('Ask through', { exact: true })).toHaveValue('direct');
	await expect(row.getByLabel('DNS timeout (s)', { exact: true })).toHaveValue('30');

	api.fail.set('PUT /apis/configs/dns', 'dns.groups[0].servers[1] "1.1.1.1:5300" is refused');
	await row.getByLabel('DNS servers', { exact: true }).fill('1.1.1.1:53\n1.1.1.1:5300');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(form.getByRole('alert')).toContainText('is refused');
	await expect(unsaved(form)).toBeVisible();
	api.fail.clear();

	await form.getByRole('button', { name: 'Remove DNS default' }).click();
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.dns).toEqual({});

	await page.goto('/?lang=zh#/settings');
	await showSection(page, 'dns');
	const zh = dnsForm(page);
	await expect(zh.locator('[data-dns-groups-empty]')).toHaveText(
		'尚无 DNS：TUN 和 TPROXY 询问查询原本发往的服务器，规则把域名交给其代理解析。'
	);
	await zh.getByRole('button', { name: '添加 DNS' }).click();
	await zh.getByLabel('名称', { exact: true }).fill('main');
	await expect(zh.getByLabel('查询方式', { exact: true }).locator('option:checked')).toHaveText(
		'使用它的规则'
	);
	await zh.getByLabel('DNS 服务器', { exact: true }).fill('x');
	await zh.getByRole('button', { name: '保存并应用' }).click();
	await expect(zh.locator('[id$="-servers-error"]')).toHaveText(
		'每行写一个服务器，格式为 IP[:port]、udp://IP[:port]、tcp://host[:port] 或 tls://host[:port]，TLS 可加 ?sni=名称。'
	);
	await zh.getByLabel('DNS 服务器', { exact: true }).fill('udp://8.8.8.8');
	await zh.getByRole('switch', { name: '默认' }).check();
	await zh.getByRole('button', { name: '保存并应用' }).click();
	await expect(unsaved(zh)).toHaveCount(0);
	expect(api.dns).toEqual({
		groups: [{ name: 'main', default: true, servers: ['udp://8.8.8.8'] }]
	});
});

test('DNS: hosts files, of this machine or downloaded, are added to a DNS, run once saved and are updated on demand', async ({
	page,
	api
}) => {
	api.dns = { groups: [{ name: 'main', default: true, servers: ['1.1.1.1'] }] };
	await page.goto('/#/settings/dns');
	const form = dnsForm(page);
	const row = form.locator('[data-dns-group="main"]');
	const files = row.locator('[data-hosts-files]');
	await expect(files.getByRole('heading', { name: 'Hosts files' })).toBeVisible();
	await expect(files.locator('[data-source]')).toHaveCount(0);

	// A hosts file added is a URL, focused; what does not read is marked on it.
	await files.getByRole('button', { name: 'Add a hosts file' }).click();
	const download = files.locator('[data-source]').nth(0);
	const url = download.getByRole('textbox', { name: 'URL', exact: true });
	await expect(url).toBeFocused();
	// A hosts file is a hosts file: there is no format to choose.
	await expect(download.getByLabel('Format', { exact: true })).toHaveCount(0);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(url).toHaveAccessibleDescription(/Give an http:\/\/ or https:\/\/ URL\./);
	expect(api.writes).toEqual([]);
	await url.fill('https://hosts.example/blocklist');
	await download.getByLabel('Update', { exact: true }).selectOption({ label: 'Every 12 hours' });
	await download
		.getByLabel('Download through', { exact: true })
		.selectOption({ label: 'Through rule office' });
	await files.getByRole('button', { name: 'Add a hosts file' }).click();
	const file = files.locator('[data-source]').nth(1);
	await file.getByRole('radio', { name: 'File', exact: true }).check();
	await file.getByLabel('File path', { exact: true }).fill('./hosts.d/lan');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.dns).toEqual({
		groups: [
			{
				name: 'main',
				default: true,
				servers: ['1.1.1.1'],
				hosts_files: [
					{
						url: 'https://hosts.example/blocklist',
						update_interval: '12h',
						download_rule: 'office'
					},
					{ file: './hosts.d/lan' }
				]
			}
		]
	});

	// Saved, they run: the download shows, then what each maps, and they can be read again.
	await expect(download.locator('[data-source-state]')).toHaveAttribute(
		'data-source-state',
		'loading'
	);
	await expect(file.locator('[data-source-state]')).toHaveAttribute('data-source-state', 'ready');
	const update = files.getByRole('button', { name: 'Update now' });
	await expect(update).toBeDisabled();
	const now = new Date().toISOString();
	api.hostsFileStatus = [
		{
			name: 'main',
			entries: 80002,
			sources: [
				{ entries: 80000, skipped: 3, format: 'hosts', updated: now },
				{ entries: 2, format: 'hosts', updated: now }
			]
		}
	];
	await expect(files.locator('[data-hosts-files-count]')).toHaveText('Domains: 80002');
	await expect(download.locator('[data-source-count]')).toHaveText('Domains: 80000');
	await expect(download.locator('[data-source-skipped]')).toHaveText('Not understood: 3');
	// The format of a hosts file goes without saying.
	await expect(download.locator('[data-source-format]')).toHaveCount(0);
	await expect(update).toBeEnabled();
	await update.click();
	await expect(toast(page, 'Updating the hosts files of “main”.')).toBeVisible();
	expect(api.writes.at(-1)).toEqual({
		method: 'POST',
		path: '/apis/configs/dns/main/hosts-files/refresh',
		body: null
	});

	// Removed, the other keeps its state; saved, none is left.
	await download.getByRole('button', { name: 'Remove source 1' }).click();
	await expect(files.getByRole('button', { name: 'Add a hosts file' })).toBeFocused();
	await expect(files.locator('[data-source]').nth(0).locator('[data-source-count]')).toHaveText(
		'Domains: 2'
	);
	await files
		.locator('[data-source]')
		.nth(0)
		.getByRole('button', { name: 'Remove source 1' })
		.click();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.dns).toEqual({ groups: [{ name: 'main', default: true, servers: ['1.1.1.1'] }] });
});
