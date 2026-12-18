import { protocolRulesFixture } from './fixtures/api.ts';
import { form, heading, LEGACY, shoot, unsaved } from './fixtures/rulesPage.ts';
import { expect, test } from './fixtures/test.ts';

// The listen protocols of a rule: Shadowsocks, several protocols on one port and their credentials,
// in both geometries and languages.

test('Shadowsocks: checking it adds a row with a default cipher; the entry saves beside the shared password, reopens checked, hides in forward mode and fits a phone', async ({
	page,
	api
}) => {
	const ss = page.getByRole('group', { name: 'Shadowsocks', exact: true });
	const cipher = () => ss.getByLabel('Cipher', { exact: true });
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/#/new');
	await expect(heading(page)).toHaveText('New rule');
	await expect(page.getByRole('checkbox', { name: 'Shadowsocks' })).not.toBeChecked();
	await expect(ss).toHaveCount(0);
	await page.getByRole('checkbox', { name: 'Shadowsocks' }).check();
	await expect(cipher()).toHaveValue('aes-256-gcm');
	await expect(cipher().locator('option').first()).toHaveText('aes-128-gcm');
	await expect(cipher().locator('option', { hasText: 'aes-256-gcm' })).toHaveCount(1);
	await page.getByLabel('Rule name', { exact: true }).fill('ss');
	await page.getByLabel('Port', { exact: true }).fill('18200');
	await page.getByLabel('Password', { exact: true }).fill('placeholder');
	await expect(unsaved(page)).toBeVisible();
	await shoot(page, 'desktop-editor-cipher');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(page).toHaveURL(/#\/rules\/ss$/);
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.writes).toEqual([
		{
			method: 'POST',
			path: '/apis/configs/rules',
			body: {
				name: 'ss',
				listen: {
					host: '127.0.0.1',
					port: 18200,
					password: 'placeholder',
					protocols: [...LEGACY, { type: 'ss', cipher: 'aes-256-gcm' }]
				},
				forward: {}
			}
		}
	]);

	// A fresh load reads the saved entry back into the row.
	await page.reload();
	await expect(heading(page)).toHaveText('ss');
	await expect(page.getByRole('checkbox', { name: 'Shadowsocks' })).toBeChecked();
	await expect(cipher()).toHaveValue('aes-256-gcm');
	await expect(page.getByLabel('Username', { exact: true })).toHaveValue('');
	await page.getByRole('radio', { name: 'Port forward' }).check();
	await expect(ss).toHaveCount(0);
	await expect(page.getByRole('checkbox', { name: 'Shadowsocks' })).toHaveCount(0);
	await page.getByRole('radio', { name: 'Proxy' }).check();
	await expect(cipher()).toHaveValue('aes-256-gcm');

	await page.setViewportSize({ width: 390, height: 844 });
	await cipher().scrollIntoViewIfNeeded();
	const box = (await cipher().boundingBox())!;
	expect(box.x).toBeGreaterThanOrEqual(0);
	expect(box.x + box.width).toBeLessThanOrEqual(390);
	await shoot(page, 'mobile-editor-cipher');

	await page.goto('/?lang=zh#/rules/ss');
	await expect(ss.getByLabel('加密方式', { exact: true })).toHaveValue('aes-256-gcm');
	await expect(ss.getByRole('checkbox', { name: '单独凭据' })).not.toBeChecked();
});

test('listen protocols: one checked scheme is a single-protocol port, several share the credentials unless a row is custom; the top band and rows fit both geometries in en and zh', async ({
	page,
	api
}) => {
	api.rules.push(...structuredClone(protocolRulesFixture));
	const general = page.getByRole('group', { name: 'General', exact: true });
	const protocols = page.getByRole('group', { name: 'Protocols', exact: true });
	const row = (name: string) => page.getByRole('group', { name, exact: true });
	const checked = () =>
		protocols
			.getByRole('checkbox')
			.evaluateAll((boxes) =>
				boxes
					.filter((box) => (box as HTMLInputElement).checked)
					.map((box) => box.closest('label')!.textContent!.trim())
			);

	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/#/rules/lab');
	await expect(heading(page)).toHaveText('lab');
	// General carries name, switch and what the rule does; the route follows, then the entry and
	// the exit chain, whose way the routes of a proxy rule fork.
	await expect(form(page).locator('.band > .band-title')).toHaveText([
		'General',
		'Route',
		'Entry',
		'Exit chain'
	]);
	await expect(general.getByLabel('Rule name', { exact: true })).toHaveValue('lab');
	await expect(general.getByRole('switch', { name: 'Enabled' })).not.toBeChecked();
	await expect(general.getByRole('radio', { name: 'Proxy' })).toBeChecked();
	await expect(page.getByRole('radio', { name: 'Port on this machine' })).toBeChecked();
	await expect(protocols.locator('label')).toHaveText([
		'HTTP',
		'SOCKS5',
		'SOCKS4',
		'SSH',
		'Shadowsocks'
	]);
	await expect.poll(checked).toEqual(['HTTP', 'SOCKS5', 'SOCKS4', 'SSH']);
	// Shared credentials come first; a row of its own per protocol is folded until asked for.
	await expect(row('HTTP')).toHaveCount(0);
	await page.getByText('Different credentials per protocol').click();
	await expect(row('HTTP').getByRole('checkbox', { name: 'Custom credentials' })).not.toBeChecked();
	await expect(row('HTTP').getByLabel('Username', { exact: true })).toHaveCount(0);

	// Keyboard: Space toggles a protocol like any checkbox; one left checked is a single-protocol port.
	await protocols.getByRole('checkbox', { name: 'HTTP' }).focus();
	await page.keyboard.press('Space');
	await protocols.getByRole('checkbox', { name: 'SOCKS4' }).uncheck();
	await protocols.getByRole('checkbox', { name: 'SSH' }).uncheck();
	await expect.poll(checked).toEqual(['SOCKS5']);
	await expect(row('HTTP')).toHaveCount(0);
	await expect(row('SOCKS5')).toHaveCount(1);
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.writes.at(-1)!.body).toMatchObject({
		listen: {
			username: 'demo',
			password: 'placeholder',
			protocols: [{ type: 'socks5' }]
		}
	});

	// Several schemes: SOCKS5 keeps the shared credentials, Shadowsocks gets its own password.
	await protocols.getByRole('checkbox', { name: 'HTTP' }).check();
	await protocols.getByRole('checkbox', { name: 'Shadowsocks' }).check();
	await row('Shadowsocks').getByRole('checkbox', { name: 'Custom credentials' }).check();
	await expect(row('Shadowsocks').getByLabel('Password', { exact: true })).toHaveAttribute(
		'type',
		'password'
	);
	await row('Shadowsocks').getByLabel('Password', { exact: true }).fill('ss-secret');
	await row('Shadowsocks')
		.getByLabel('Cipher', { exact: true })
		.selectOption('chacha20-ietf-poly1305');
	await expect(page.getByLabel('Password', { exact: true })).toHaveCount(2);
	await shoot(page, 'desktop-editor-protocols-en');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.writes.at(-1)!.body).toMatchObject({
		listen: {
			username: 'demo',
			password: 'placeholder',
			protocols: [
				{ type: 'http' },
				{ type: 'socks5' },
				{ type: 'ss', password: 'ss-secret', cipher: 'chacha20-ietf-poly1305' }
			]
		}
	});
	expect(await page.content()).not.toContain('placeholder="placeholder"');

	// Reopened from the mock, the same rows and fields come back.
	await page.reload();
	await expect(heading(page)).toHaveText('lab');
	await expect.poll(checked).toEqual(['HTTP', 'SOCKS5', 'Shadowsocks']);
	await expect(
		row('Shadowsocks').getByRole('checkbox', { name: 'Custom credentials' })
	).toBeChecked();
	await expect(row('Shadowsocks').getByLabel('Password', { exact: true })).toHaveValue('ss-secret');
	await expect(row('Shadowsocks').getByLabel('Cipher', { exact: true })).toHaveValue(
		'chacha20-ietf-poly1305'
	);
	await page.getByText('Different credentials per protocol').click();
	await expect(
		row('SOCKS5').getByRole('checkbox', { name: 'Custom credentials' })
	).not.toBeChecked();

	// Unchecking a scheme or switching to forward keeps the draft; the body omits what is off.
	await protocols.getByRole('checkbox', { name: 'Shadowsocks' }).uncheck();
	await expect(row('Shadowsocks')).toHaveCount(0);
	await page.getByRole('radio', { name: 'Port forward' }).check();
	await expect(protocols).toHaveCount(0);
	await page.getByLabel('Target port', { exact: true }).fill('5432');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.writes.at(-1)!.body).toEqual({
		name: 'lab',
		disabled: true,
		listen: { host: '127.0.0.1', port: 18100 },
		forward: { port: 5432 }
	});
	await page.getByRole('radio', { name: 'Proxy' }).check();
	await expect.poll(checked).toEqual(['HTTP', 'SOCKS5']);
	await protocols.getByRole('checkbox', { name: 'Shadowsocks' }).check();
	await expect(row('Shadowsocks').getByLabel('Password', { exact: true })).toHaveValue('ss-secret');
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(page)).toHaveCount(0);
	expect(api.writes.at(-1)!.body).toMatchObject({
		listen: {
			protocols: [
				{ type: 'http' },
				{ type: 'socks5' },
				{ type: 'ss', password: 'ss-secret', cipher: 'chacha20-ietf-poly1305' }
			]
		}
	});

	// An explicit stored list reopens as is: one scheme with its own credentials.
	await page.goto('/#/rules/ss-only');
	await expect(heading(page)).toHaveText('ss-only');
	await expect.poll(checked).toEqual(['Shadowsocks']);
	await expect(row('Shadowsocks').getByLabel('Password', { exact: true })).toHaveValue(
		'placeholder'
	);
	await expect(row('Shadowsocks').getByLabel('Cipher', { exact: true })).toHaveValue(
		'chacha20-ietf-poly1305'
	);

	// Mixed rule in Chinese on a phone with the SOCKS5 custom row open: labels, no overflow.
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/?lang=zh#/rules/mixed');
	await expect(heading(page)).toHaveText('mixed');
	const zhGeneral = page.getByRole('group', { name: '基本信息', exact: true });
	await expect(zhGeneral.getByRole('radio', { name: '代理' })).toBeChecked();
	await expect(page.getByRole('radio', { name: '本机端口' })).toBeChecked();
	await expect(page.getByRole('group', { name: '协议', exact: true }).locator('label')).toHaveText([
		'HTTP',
		'SOCKS5',
		'SOCKS4',
		'SSH',
		'Shadowsocks'
	]);
	await expect(row('SOCKS5').getByRole('checkbox', { name: '单独凭据' })).toBeChecked();
	await expect(row('SOCKS5').getByLabel('用户名', { exact: true })).toHaveValue('socks-user');
	await expect(row('SOCKS5').getByLabel('密码', { exact: true })).toHaveValue('socks-pass');
	await expect(row('HTTP').getByRole('checkbox', { name: '单独凭据' })).not.toBeChecked();
	await row('SOCKS5').getByLabel('密码', { exact: true }).scrollIntoViewIfNeeded();
	await shoot(page, 'mobile-editor-protocols-zh');
	await page.setViewportSize({ width: 1280, height: 800 });
	await row('SOCKS5').getByLabel('密码', { exact: true }).scrollIntoViewIfNeeded();
	await shoot(page, 'desktop-editor-protocols-zh');
	expect(api.writes).toHaveLength(4);
});

test('protocol credentials align below their controls on desktop and stack on phones', async ({
	page,
	api
}) => {
	api.rules.push(...structuredClone(protocolRulesFixture));
	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/#/rules/mixed');
	await expect(heading(page)).toHaveText('mixed');
	const protocols = page.getByRole('group', { name: 'Protocols', exact: true });
	for (const label of ['HTTP', 'SOCKS5', 'SOCKS4', 'SSH', 'Shadowsocks']) {
		await protocols.getByRole('checkbox', { name: label, exact: true }).check();
		await page
			.getByRole('group', { name: label, exact: true })
			.getByRole('checkbox', { name: 'Custom credentials' })
			.check();
	}
	for (const width of [1280, 390]) {
		await page.setViewportSize({ width, height: 844 });
		const positions = await page.evaluate(() =>
			['http', 'socks5', 'socks4', 'ssh', 'ss'].map((type) => {
				const rect = (field: string) => {
					const { x, y, width, height } = document
						.getElementById(`protocol-${type}-${field}`)!
						.getBoundingClientRect();
					return { x, y, width, height };
				};
				return {
					type,
					control: rect('custom'),
					first: rect(type === 'ss' ? 'cipher' : 'username'),
					password: type === 'socks4' ? null : rect('password')
				};
			})
		);
		for (const { type, control, first, password } of positions) {
			expect(first.y, `${type} fields below control at ${width}px`).toBeGreaterThan(
				control.y + control.height
			);
			if (!password) continue;
			expect(password.width).toBeCloseTo(first.width, 0);
			if (width === 1280) {
				expect(password.y, `${type} fields share a row`).toBeCloseTo(first.y, 0);
				expect(password.x).toBeGreaterThan(first.x + first.width);
			} else {
				expect(password.x, `${type} fields share a column`).toBeCloseTo(first.x, 0);
				expect(password.y).toBeGreaterThan(first.y + first.height);
			}
		}
		for (const label of ['HTTP', 'Shadowsocks']) {
			await page.getByRole('group', { name: label, exact: true }).scrollIntoViewIfNeeded();
			await shoot(page, `protocol-fields-${width}-${label}`);
		}
	}
});
