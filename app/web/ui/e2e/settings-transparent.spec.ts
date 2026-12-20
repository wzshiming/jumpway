import { expect, test } from './fixtures/test.ts';
import { transparentForm, tproxyForm, tunForm, unsaved, writes } from './helpers/settings.ts';

// The share of the traffic between TUN and TPROXY, on one page with their settings.

test('Transparent proxy: the matrix shows each part defined as rules, saves the share, and holds the TUN and TPROXY forms', async ({
	page,
	api
}) => {
	await page.goto('/#/settings/transparent-proxy');
	const form = transparentForm(page);
	await expect(tunForm(page)).toBeVisible();
	await expect(tproxyForm(page)).toBeVisible();
	await expect(form.locator('[data-capture-definition="tcp4:tun"]')).toHaveText('tcp4 · captures');

	await form.locator('[data-capture-choice="udp6:tproxy"]').check();
	await expect(form.locator('[data-capture-definition="udp6:tproxy"]')).toHaveText(
		'udp6 · captures'
	);
	await expect(form.locator('[data-capture-definition="udp6:tun"]')).toHaveText(
		'pass:udp6 · lets through'
	);
	await expect(form.locator('[data-capture-custom]')).toBeVisible();
	await expect(unsaved(form)).toHaveCount(1);
	await form.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(form)).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/capture/share']);
	expect(api.captureAssign).toEqual({
		tcp4: 'tun',
		tcp6: 'tun',
		udp4: 'tun',
		udp6: 'tproxy',
		dns: ''
	});

	// The old addresses of the TUN and TPROXY sections open the same page.
	await page.goto('/#/settings/tproxy');
	await expect(transparentForm(page)).toBeVisible();
});
