import type { Page } from '@playwright/test';
import { builder, exitHops, hopUrls, hover, unsaved } from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';

// The URL builder of the hop editor: goldens, prefill, layers, options and raw commands.

// The URL of the exit node, hop 1: the map of the exit chain shows its hops as connections pass
// them, so it is the last, picked there to be edited.
async function exitNodeRow(page: Page) {
	await exitHops(page).last().click();
	return hopUrls(page).first();
}

test('the URL builder: four goldens, prefill, and Cancel/Escape leave the row untouched', async ({
	page
}) => {
	await page.goto('/#/rules/office');
	const row = await exitNodeRow(page);
	await expect(row).toHaveValue('socks5://demo:placeholder@hop-a.example:1080');
	const wand = row.locator('..').getByRole('button', { name: 'Build…' });
	await hover(page, wand);
	await expect(page.locator('#tooltip')).toHaveText('Build…');
	await wand.click();
	const dialog = builder(page);
	await expect(dialog).toBeVisible();
	expect(await dialog.evaluate((element) => element.matches(':modal'))).toBe(true);
	await expect(dialog.getByLabel('Protocol', { exact: true })).toHaveValue('socks5');
	await expect(dialog.getByLabel('Username', { exact: true })).toHaveValue('demo');
	await expect(dialog.getByLabel('Username', { exact: true })).toBeFocused();
	await expect(dialog.getByLabel('Password', { exact: true })).toHaveValue('placeholder');
	await expect(dialog.getByLabel('Password', { exact: true })).toHaveAttribute('type', 'password');
	await expect(dialog.getByLabel('Host', { exact: true })).toHaveValue('hop-a.example');
	await expect(dialog.getByLabel('Port', { exact: true })).toHaveValue('1080');
	const preview = dialog.locator('output');
	await expect(preview).toHaveText('socks5://demo:placeholder@hop-a.example:1080');

	// Golden 1: encoded credentials. Enter in a field submits only while the URL is valid.
	await dialog.getByLabel('Username', { exact: true }).fill('u');
	await dialog.getByLabel('Password', { exact: true }).fill('p@ss');
	await dialog.getByLabel('Host', { exact: true }).fill('');
	await expect(preview).toHaveText('socks5://u:p%40ss@:1080');
	await expect(dialog.getByRole('button', { name: 'Use URL' })).toBeDisabled();
	await expect(dialog.locator('#url-builder-hint')).toHaveText(
		'Host and a numeric port are required.'
	);
	await dialog.getByLabel('Host', { exact: true }).press('Enter');
	await expect(dialog).toBeVisible();
	await dialog.getByLabel('Host', { exact: true }).fill('h');
	await expect(preview).toHaveText('socks5://u:p%40ss@h:1080');
	await dialog.getByLabel('Host', { exact: true }).press('Enter');
	await expect(dialog).toHaveCount(0);
	await expect(row).toHaveValue('socks5://u:p%40ss@h:1080');
	await expect(row).toBeFocused();
	await expect(unsaved(page)).toBeVisible();

	// Golden 2: shadowsocks puts the cipher in the userinfo and defaults the port.
	await wand.click();
	await dialog.getByLabel('Protocol', { exact: true }).selectOption('shadowsocks');
	await expect(dialog.getByLabel('Encryption method', { exact: true })).toHaveValue('aes-256-gcm');
	await expect(dialog.getByLabel('Port', { exact: true })).toHaveValue('8379');
	await expect(dialog.getByRole('button', { name: 'Use URL' })).toBeDisabled();
	await expect(dialog.locator('#url-builder-hint')).toHaveText(
		'Host, a numeric port, encryption method, and password are required.'
	);
	await dialog.getByLabel('Password', { exact: true }).fill('secret');
	await dialog.getByLabel('Host', { exact: true }).fill('host');
	await expect(preview).toHaveText('ss://aes-256-gcm:secret@host:8379');
	await dialog.getByRole('button', { name: 'Use URL' }).click();
	await expect(row).toHaveValue('ss://aes-256-gcm:secret@host:8379');

	// Prefill from an ss:// URL, then golden 3: ssh with an encoded identity file.
	await wand.click();
	await expect(dialog.getByLabel('Protocol', { exact: true })).toHaveValue('shadowsocks');
	await expect(dialog.getByLabel('Encryption method', { exact: true })).toHaveValue('aes-256-gcm');
	await expect(dialog.getByLabel('Password', { exact: true })).toHaveValue('secret');
	await dialog.getByLabel('Protocol', { exact: true }).selectOption('ssh');
	await expect(dialog.getByLabel('Port', { exact: true })).toHaveValue('22');
	await dialog.getByLabel('Username', { exact: true }).fill('user');
	await dialog.getByLabel('Host', { exact: true }).fill('host');
	await dialog.getByText('Options', { exact: true }).click();
	await dialog.getByLabel('Identity file').fill('~/.ssh/id_ed25519');
	await expect(preview).toHaveText('ssh://user@host:22?identity_file=~/.ssh/id_ed25519');
	await dialog.getByRole('button', { name: 'Use URL' }).click();
	await expect(row).toHaveValue('ssh://user@host:22?identity_file=~/.ssh/id_ed25519');

	// Golden 4: bare IPv6 gets brackets; Cancel and Escape change nothing.
	await wand.click();
	await expect(dialog.getByLabel('Identity file')).toHaveValue('~/.ssh/id_ed25519');
	await dialog.getByLabel('Protocol', { exact: true }).selectOption('socks5');
	await dialog.getByLabel('Host', { exact: true }).fill('::1');
	await expect(preview).toHaveText('socks5://[::1]:1080');
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	await expect(dialog).toHaveCount(0);
	await expect(row).toHaveValue('ssh://user@host:22?identity_file=~/.ssh/id_ed25519');
	await expect(wand).toBeFocused();
	await wand.click();
	await dialog.getByLabel('Host', { exact: true }).fill('changed');
	await page.keyboard.press('Escape');
	await expect(dialog).toHaveCount(0);
	await expect(row).toHaveValue('ssh://user@host:22?identity_file=~/.ssh/id_ed25519');
	await expect(wand).toBeFocused();
	await wand.click();
	await dialog.getByLabel('Protocol', { exact: true }).selectOption('socks5');
	await dialog.getByLabel('Host', { exact: true }).fill('::1');
	await dialog.getByRole('button', { name: 'Use URL' }).click();
	await expect(row).toHaveValue('socks5://[::1]:1080');
});

test('the URL builder: any layers stacked under the protocol, over any network', async ({
	page
}) => {
	await page.goto('/#/rules/office');
	const row = await exitNodeRow(page);
	const wand = row.locator('..').getByRole('button', { name: 'Build…' });
	await wand.click();
	const dialog = builder(page);
	const preview = dialog.locator('output');
	const stack = dialog.locator('[data-builder-stack]');
	const network = dialog.getByLabel('Network');
	const port = dialog.getByLabel('Port', { exact: true });
	const addLayer = stack.getByRole('button', { name: 'Add layer' });

	await expect(stack.getByLabel('Protocol', { exact: true })).toHaveValue('socks5');
	await expect(network).toHaveValue('');
	await addLayer.click();
	await expect(stack.getByLabel('Layer 1')).toBeFocused();
	await expect(stack.getByLabel('Layer 1')).toHaveValue('tls');
	await addLayer.click();
	await stack.getByLabel('Layer 2').selectOption('zstd');
	await addLayer.click();
	await stack.getByLabel('Layer 3').selectOption('quic');
	await expect(preview).toHaveText('socks5+tls+zstd+quic://demo:placeholder@hop-a.example:1080');
	await network.selectOption('tcp');
	await expect(dialog.locator('#url-builder-stack-error')).toHaveText(
		'"quic" needs a datagram carrier beneath it.'
	);
	await expect(dialog.getByRole('button', { name: 'Use URL' })).toBeDisabled();
	await network.selectOption('udp');
	await expect(dialog.locator('#url-builder-stack-error')).toHaveCount(0);
	await stack.locator('[data-builder-options="tls"]').getByText('Options', { exact: true }).click();
	await dialog.getByLabel('TLS server name').fill('proxy.example');
	await expect(preview).toHaveText(
		'socks5+tls+zstd+quic+udp://demo:placeholder@hop-a.example:1080?tls_server_name=proxy.example'
	);
	await dialog.getByRole('button', { name: 'Use URL' }).click();
	await expect(row).toHaveValue(
		'socks5+tls+zstd+quic+udp://demo:placeholder@hop-a.example:1080?tls_server_name=proxy.example'
	);

	// Read back, then reshape: HTTP straight over TLS is https on 443.
	await wand.click();
	await expect(stack.getByLabel('Layer 3')).toHaveValue('quic');
	await expect(network).toHaveValue('udp');
	await stack.getByLabel('Protocol', { exact: true }).selectOption('http');
	await expect(port).toHaveValue('443');
	await stack.getByRole('button', { name: 'Remove' }).nth(2).click();
	await stack.getByRole('button', { name: 'Remove' }).nth(1).click();
	await network.selectOption('');
	await dialog.getByLabel('TLS server name').fill('');
	await dialog.getByLabel('Host', { exact: true }).fill('proxy.example');
	await expect(preview).toHaveText('https://proxy.example:443');

	// A unix network takes a socket path.
	await stack.getByLabel('Protocol', { exact: true }).selectOption('ssh');
	await stack.getByRole('button', { name: 'Remove' }).click();
	await network.selectOption('unix');
	await expect(dialog.getByLabel('Host', { exact: true })).toHaveCount(0);
	await expect(port).toHaveCount(0);
	await dialog.getByLabel('Socket path').fill('/run/proxy.sock');
	await expect(preview).toHaveText('ssh+unix:///run/proxy.sock');
	await dialog.getByRole('button', { name: 'Use URL' }).click();
	await expect(row).toHaveValue('ssh+unix:///run/proxy.sock');

	await wand.click();
	await stack.getByLabel('Protocol', { exact: true }).selectOption('exec');
	await expect(network).toHaveCount(0);
	await dialog.getByLabel('Command').fill('docker exec -i ctr');
	await dialog.getByRole('button', { name: 'Use URL' }).click();
	await expect(row).toHaveValue('exec:docker exec -i ctr');
});

test('the URL builder: each layer shows its own options, each option once', async ({ page }) => {
	await page.goto('/#/rules/office');
	const row = await exitNodeRow(page);
	await row.locator('..').getByRole('button', { name: 'Build…' }).click();
	const dialog = builder(page);
	const stack = dialog.locator('[data-builder-stack]');
	const preview = dialog.locator('output');

	await stack.getByLabel('Protocol', { exact: true }).selectOption('ssh');
	const ssh = stack.locator('[data-builder-options="ssh"]');
	await expect(ssh.getByLabel('Identity file')).toBeHidden();
	await ssh.getByText('Options', { exact: true }).click();
	await expect(ssh.getByLabel('Identity file')).toBeVisible();
	await expect(ssh.getByLabel('UDP relay')).toHaveValue('');
	await dialog.getByLabel('Host', { exact: true }).fill('jump.example');
	await ssh.getByLabel('Identity file').fill('~/.ssh/id_ed25519');
	await ssh.getByLabel('UDP relay').selectOption('python3');
	await ssh.getByLabel('UDP command').fill('nc -u %h %p');
	await expect(dialog.locator('#url-builder-hint')).toHaveText(
		'Set either a UDP relay or a UDP command, not both.'
	);
	await ssh.getByLabel('UDP command').fill('');

	// The TLS options sit under the tls layer; a second TLS-like layer below shares them.
	await stack.getByRole('button', { name: 'Add layer' }).click();
	const tls = stack.locator('[data-builder-options="tls"]');
	await tls.getByText('Options', { exact: true }).click();
	await expect(tls.getByLabel('TLS server name')).toHaveAttribute('placeholder', 'jump.example');
	await tls.getByLabel('TLS server name').fill('ssh.example');
	await tls.getByLabel('Skip certificate verification').check();
	await stack.getByRole('button', { name: 'Add layer' }).click();
	await stack.getByLabel('Layer 2').selectOption('quic');
	await dialog.getByLabel('Network').selectOption('udp');
	await expect(stack.locator('[data-builder-options="quic"]')).toHaveText(
		'Its other options are set on Layer 1: a URL sets each option once, on the outermost layer that takes it.'
	);
	await expect(ssh.locator('summary')).toHaveText('Options (2 set)');
	await expect(preview).toHaveText(
		'ssh+tls+quic+udp://jump.example:22?identity_file=~/.ssh/id_ed25519&udp_relay=python3&tls_server_name=ssh.example&tls_skip_verify=true'
	);
	await dialog.getByRole('button', { name: 'Use URL' }).click();
	await expect(row).toHaveValue(
		'ssh+tls+quic+udp://jump.example:22?identity_file=~/.ssh/id_ed25519&udp_relay=python3&tls_server_name=ssh.example&tls_skip_verify=true'
	);

	// Read back, with a parameter the builder does not know kept as it was.
	await row.fill('socks5+tls://h:1080?tls_ca_file=/ca.pem&future_option=1');
	await row.locator('..').getByRole('button', { name: 'Build…' }).click();
	await expect(
		stack.locator('[data-builder-options="tls"]').getByLabel('CA certificate file')
	).toHaveValue('/ca.pem');
	await expect(dialog.getByLabel('Other parameters')).toHaveValue('future_option=1');
	await expect(preview).toHaveText('socks5+tls://h:1080?tls_ca_file=/ca.pem&future_option=1');
	await dialog.getByRole('button', { name: 'Cancel' }).click();
});

test('the URL builder: command and netcat hops take one raw command field, no host or port', async ({
	page,
	api
}) => {
	await page.goto('/#/rules/office');
	const row = await exitNodeRow(page);
	const wand = row.locator('..').getByRole('button', { name: 'Build…' });
	await wand.click();
	const dialog = builder(page);
	const protocol = dialog.getByLabel('Protocol', { exact: true });
	const command = dialog.getByLabel('Command');
	const fields = dialog.locator('[data-builder-fields] :is(input, select)');
	const preview = dialog.locator('output');
	const hint = dialog.locator('#url-builder-hint');
	const useURL = dialog.getByRole('button', { name: 'Use URL' });

	await protocol.selectOption('command');
	await expect(fields).toHaveCount(1);
	await expect(dialog.getByLabel('Host', { exact: true })).toHaveCount(0);
	await expect(dialog.getByLabel('Port', { exact: true })).toHaveCount(0);
	await expect(command).toHaveValue('');
	await expect(command).toHaveAttribute('placeholder', 'nc %h %p');
	await expect(preview).toHaveText('cmd:');
	await expect(useURL).toBeDisabled();
	await expect(hint).toHaveText('A command is required.');
	await command.fill('   ');
	await expect(preview).toHaveText('cmd:');
	await expect(useURL).toBeDisabled();
	await command.fill('ssh -W %h:%p jump');
	await expect(preview).toHaveText('cmd:ssh -W %h:%p jump');
	await expect(hint).toHaveText('');
	await command.press('Enter');
	await expect(dialog).toHaveCount(0);
	await expect(row).toHaveValue('cmd:ssh -W %h:%p jump');
	await expect(unsaved(page)).toBeVisible();

	// Prefill from cmd:, then netcat: the command is optional and the prefix alone is valid.
	await wand.click();
	await expect(protocol).toHaveValue('command');
	await expect(command).toHaveValue('ssh -W %h:%p jump');
	await expect(command).toBeFocused();
	await protocol.selectOption('netcat');
	const prefix = dialog.getByLabel('Execution prefix');
	await expect(fields).toHaveCount(1);
	await expect(prefix).toHaveValue('');
	await expect(prefix).toHaveAttribute('placeholder', 'ssh jump');
	await expect(preview).toHaveText('nc:');
	await expect(useURL).toBeEnabled();
	await expect(hint).toHaveText('');
	await prefix.fill('ssh jump');
	await expect(preview).toHaveText('nc:ssh jump');
	await useURL.click();
	await expect(dialog).toHaveCount(0);
	await expect(row).toHaveValue('nc:ssh jump');

	await wand.click();
	await expect(protocol).toHaveValue('netcat');
	await expect(prefix).toHaveValue('ssh jump');
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	await expect(dialog).toHaveCount(0);
	await expect(row).toHaveValue('nc:ssh jump');

	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.writes[0].body).toMatchObject({
		forward: {
			way: [
				{ lb: ['nc:ssh jump'] },
				{ lb: ['ssh://ops@bastion.example:22', 'ssh://ops@bastion-2.example:22'] }
			]
		}
	});
});
