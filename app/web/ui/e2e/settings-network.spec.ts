import { noProxyFixture } from './fixtures/api.ts';
import { expect, test } from './fixtures/test.ts';
import {
	addressForm,
	bypassForm,
	dnsForm,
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
		/ Stored in \/home\/alice\/\.jumpway\/cache\/iplocation$/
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
	const download = form.getByLabel('Download databases through', { exact: true });
	await expect(download).toHaveValue('');
	await expect(download).toHaveAccessibleDescription(/forward way carries the download/);
	const offered = await download.locator('option').allTextContents();
	expect(offered[0]).toBe('Direct (honors HTTP(S)_PROXY)');
	expect(offered).toContain('Rule office');
	for (const forward of ['mirror', 'db-tunnel', 'lan-entry', 'orphan'])
		expect(offered).not.toContain('Rule ' + forward);
	await download.selectOption({ label: 'Rule office' });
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

test('DNS: the defaults load filled in and are explained; edits are tracked and saved alone; an invalid server or idle is marked and focused, nothing is sent until fixed', async ({
	page,
	api
}) => {
	await page.goto('/#/settings');
	await showSection(page, 'dns');
	const form = dnsForm(page);
	const mode = form.getByLabel('Mode', { exact: true });
	const servers = form.getByLabel('DNS servers', { exact: true });
	const via = form.getByLabel('Ask through', { exact: true });
	const idle = form.getByLabel('DNS timeout (s)', { exact: true });
	await expect(mode.locator('option:checked')).toHaveText('Answer, asking over TCP');
	await expect(mode.locator('option')).toHaveText([
		'Answer, asking over TCP',
		'Answer, asking over UDP',
		'Pass (leave DNS alone)'
	]);
	await expect(servers).toHaveValue('');
	await expect(servers).toHaveAttribute('placeholder', 'Server the query was sent to');
	await expect(via.locator('option:checked')).toHaveText('The rule carrying the capture');
	await expect(via.locator('option')).toHaveText([
		'The rule carrying the capture',
		'Direct (from this machine)',
		'Rule office',
		'Rule lab'
	]);
	await expect(idle).toHaveValue('10');
	await expect(form).toHaveAccessibleDescription(
		'For the DNS queries the TUN and TPROXY entries capture, whichever rule carries them.'
	);
	await expect(form.getByRole('button', { name: 'About Mode' })).toBeVisible();
	await expect(form.getByRole('button', { name: 'About DNS servers' })).toBeVisible();
	await expect(form.getByRole('button', { name: 'About Ask through' })).toBeVisible();
	await expect(unsaved(form)).toHaveCount(0);

	await idle.fill('5');
	await expect(unsaved(form)).toBeVisible();
	await expect(unsaved(addressForm(page))).toHaveCount(0);
	await expect(unsaved(bypassForm(page))).toHaveCount(0);
	await idle.fill('');
	await expect(unsaved(form)).toHaveCount(0);
	await idle.fill('10');

	// A UDP server is an IP: a name is asked over tcp:// or tls://.
	await servers.fill('tls://dns.google\ndns.example:53');
	await idle.fill('4294967296');
	await via.focus();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(servers).toBeFocused();
	await expect(servers).toHaveAttribute('aria-invalid', 'true');
	await expect(form.locator('#dns-servers-error')).toHaveText(
		'Enter each server on its own line as IP[:port], udp://IP[:port], tcp://host[:port] or tls://host[:port], with an optional ?sni=name for TLS.'
	);
	await expect(idle).toHaveAttribute('aria-invalid', 'true');
	await expect(form.locator('#dns-idle-error')).toHaveText(
		'Enter a whole number of seconds from 0 to 4294967295.'
	);
	expect(api.writes).toEqual([]);

	await servers.fill(' tls://1.1.1.1?sni=one.one.one.one \n[2606:4700::1111]:53\n');
	await via.selectOption({ label: 'Rule office' });
	await idle.fill('7');
	await idle.focus();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(form)).toHaveCount(0);
	const want = {
		servers: ['tls://1.1.1.1?sni=one.one.one.one', '[2606:4700::1111]:53'],
		rule: 'office',
		idle: 7
	};
	expect(api.writes).toEqual([{ method: 'PUT', path: '/apis/configs/dns', body: want }]);
	expect(api.dns).toEqual(want);
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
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
	await dns
		.getByLabel('Ask through', { exact: true })
		.selectOption({ label: 'Direct (from this machine)' });
	await dns.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(dns)).toHaveCount(0);
	expect(api.dns).toEqual({ direct: true });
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

test('DNS: stored settings load, clearing them sends an empty object, a 400 keeps the draft, and the form speaks Chinese', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	// The one server of an earlier configuration was asked over TCP, and shows so.
	api.dns = { server: '1.1.1.1:53', direct: true, idle: 30 };
	await page.goto('/#/settings');
	await showSection(page, 'dns');
	const form = dnsForm(page);
	await expect(form.getByLabel('DNS servers', { exact: true })).toHaveValue('tcp://1.1.1.1:53');
	await expect(form.getByLabel('Ask through', { exact: true })).toHaveValue('direct');
	await expect(form.getByLabel('DNS timeout (s)', { exact: true })).toHaveValue('30');

	api.fail.set('PUT /apis/configs/dns', 'dns.servers[1] "1.1.1.1:5300" is refused');
	await form.getByLabel('DNS servers', { exact: true }).fill('1.1.1.1:53\n1.1.1.1:5300');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(form.getByRole('alert')).toContainText('is refused');
	await expect(unsaved(form)).toBeVisible();
	api.fail.clear();

	await form.getByLabel('DNS servers', { exact: true }).fill('');
	await form.getByLabel('Ask through', { exact: true }).selectOption('');
	await form.getByLabel('DNS timeout (s)', { exact: true }).fill('0');
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(api.dns).toEqual({});

	// The mode pass leaves the queries alone and takes no other setting, so the others are disabled
	// until another mode is chosen; the mode udp is saved with them.
	api.dns = { mode: 'pass' };
	await page.goto('/?lang=zh#/settings');
	await showSection(page, 'dns');
	const zh = dnsForm(page);
	const zhMode = zh.getByLabel('模式', { exact: true });
	const zhServers = zh.getByLabel('DNS 服务器', { exact: true });
	await expect(zhMode.locator('option:checked')).toHaveText('放行（不处理 DNS）');
	await expect(zhServers).toBeDisabled();
	await expect(zh.getByLabel('查询方式', { exact: true })).toBeDisabled();
	await expect(zh.getByLabel('DNS 超时（秒）', { exact: true })).toBeDisabled();
	await zhMode.selectOption({ label: '应答，经 UDP 询问' });
	await expect(zhServers).toBeEnabled();
	await expect(zh.getByLabel('查询方式', { exact: true }).locator('option:checked')).toHaveText(
		'承载捕获的规则'
	);
	await expect(zh.getByLabel('DNS 超时（秒）', { exact: true })).toHaveValue('10');
	await zhServers.fill('x');
	await zh.getByRole('button', { name: '保存并应用' }).click();
	await expect(zh.locator('#dns-servers-error')).toHaveText(
		'每行写一个服务器，格式为 IP[:port]、udp://IP[:port]、tcp://host[:port] 或 tls://host[:port]，TLS 可加 ?sni=名称。'
	);
	await zhServers.fill('');
	await zh.getByRole('button', { name: '保存并应用' }).click();
	await expect(unsaved(zh)).toHaveCount(0);
	expect(api.dns).toEqual({ mode: 'udp' });

	// Back to pass: what the other fields hold is neither checked nor saved.
	await zhServers.fill('x');
	await zhMode.selectOption({ label: '放行（不处理 DNS）' });
	await zh.getByRole('button', { name: '保存并应用' }).click();
	await expect(unsaved(zh)).toHaveCount(0);
	expect(api.dns).toEqual({ mode: 'pass' });
});
