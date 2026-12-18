import { modesFixture } from './fixtures/api.ts';
import { expect, test } from './fixtures/test.ts';
import { heading } from './helpers/shell.ts';

// What the tray and the web UI share: the proxy modes, and the language JumpWay keeps in its config.

test('the overview switches the proxy modes as the tray does, and the sidebar lists them', async ({
	page,
	api
}) => {
	api.status.modes = structuredClone(modesFixture);
	await page.goto('/');
	const panel = page.getByRole('region', { name: 'Proxy modes' });
	await expect(panel.getByLabel('Rule of System proxy')).toHaveValue('office');
	await expect(panel.getByLabel('Rule of TUN')).toHaveValue('');
	await expect(panel.getByLabel('Rule of TPROXY')).toHaveValue('lab');
	const sidebar = page.locator('aside [data-runtime-modes]');
	await expect(sidebar).toHaveText(/System proxy\s*office\s*TUN\s*Off\s*TPROXY\s*lab/);

	await panel.getByLabel('Rule of TUN').selectOption('office');
	await expect(panel.getByLabel('Rule of TPROXY')).toHaveValue('');
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/modes/tun', body: { rule: 'office' } }
	]);
	// Once up, the TUN names its interface, here as in the tray.
	api.status.rules![0] = { ...api.status.rules![0], tun: 'utun5' };
	await page.evaluate(() => window.dispatchEvent(new Event('focus')));
	await expect(panel.locator('[data-mode="tun"] [data-mode-state]')).toHaveText(/On\s*utun5/);
	await expect(sidebar).toHaveText(/TUN\s*office \(utun5\)\s*TPROXY\s*Off/);
});

test('the page follows the language of the tray, and its switch changes the tray’s', async ({
	page,
	api
}) => {
	api.status.language = { current: 'zh', setting: 'zh', system: 'en' };
	await page.goto('/');
	await expect(heading(page)).toHaveText('规则');
	await expect(page.getByRole('button', { name: '中文' })).toHaveAttribute('aria-pressed', 'true');

	await page.getByRole('button', { name: '跟随系统（English）' }).click();
	await expect(heading(page)).toHaveText('Rules');
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/language', body: { language: '' } }
	]);
	await expect(page.getByRole('button', { name: 'Follow system (English)' })).toHaveAttribute(
		'aria-pressed',
		'true'
	);

	// The tray chooses Chinese: the page follows once it looks again.
	api.status.language = { current: 'zh', setting: 'zh', system: 'en' };
	await page.evaluate(() => window.dispatchEvent(new Event('focus')));
	await expect(heading(page)).toHaveText('规则');
	await page.reload();
	await expect(heading(page)).toHaveText('规则');
});

test('the language switch, with its system choice, fits beside the theme switch in the sidebar', async ({
	page,
	api
}) => {
	for (const current of ['en', 'zh'] as const) {
		api.status.language = { current, setting: current, system: 'zh' };
		await page.goto('/');
		const groups = page.locator('aside [role="group"]');
		await expect(groups.first().getByRole('button')).toHaveCount(3);
		const boxes = await groups.evaluateAll((elements) =>
			elements.map((group) => {
				const box = group.getBoundingClientRect();
				const column = group.closest('aside')!.getBoundingClientRect();
				const buttons = [...group.querySelectorAll('button')].map((b) => b.getBoundingClientRect());
				return {
					top: Math.round(box.top),
					inside: box.left >= column.left && box.right <= column.right,
					oneLine: buttons.every((b) => b.height <= 32)
				};
			})
		);
		expect(boxes).toEqual([
			{ top: boxes[0].top, inside: true, oneLine: true },
			{ top: expect.closeTo(boxes[0].top, -1), inside: true, oneLine: true }
		]);
	}
});
