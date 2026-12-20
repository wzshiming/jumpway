import type { Page } from '@playwright/test';
import { noProxyFixture, rawFixture } from './fixtures/api.ts';
import { expect, test } from './fixtures/test.ts';
import {
	addressForm,
	bypassForm,
	confirmDialog,
	expectedFailure,
	notice,
	showSection,
	toast,
	unsaved,
	warning,
	writes,
	yamlForm
} from './helpers/settings.ts';
import { heading } from './helpers/shell.ts';
import type { MockApi } from './mockApi.ts';

// Settings and Advanced YAML in real Chrome against the stateful mock: what the settings forms,
// saved independently, share, and the YAML editor. The preview serves the page from
// 127.0.0.1:4173, so saving that address is not a move while any other port is. Each settings
// area has a spec of its own: settings-address, settings-network and settings-tun-tproxy.

test('save areas share their button style and only the writing form shows a spinner', async ({
	page,
	api
}) => {
	for (const width of [1280, 375]) {
		await page.setViewportSize({ width, height: 812 });
		let reference: unknown;
		for (const [route, count, sticky] of [
			['rules/office', 1, true],
			['yaml', 1, true],
			['settings', 14, false],
			['lists', 1, false]
		] as const) {
			await page.goto(`/?width=${width}#/${route}`);
			const bars = page.locator('main [data-form-actions]');
			await expect(bars).toHaveCount(count);
			for (const bar of await bars.all()) {
				const tab = await bar.evaluate(
					(element) =>
						element.closest('[data-settings-panel]')?.getAttribute('data-settings-panel') ?? null
				);
				// The lists have a page of their own.
				if (tab && tab !== 'lists')
					await page.evaluate((hash) => (location.hash = hash), '#/settings/' + tab);
				const save = bar.getByRole('button', { name: 'Save & Apply', exact: true });
				await save.scrollIntoViewIfNeeded();
				await expect(save).toBeVisible();
				await expect(save).toHaveAttribute('type', 'submit');
				await expect(save.locator('svg')).toHaveCount(1);
				const appearance = await save.evaluate((button) => {
					const style = getComputedStyle(button);
					return {
						height: button.getBoundingClientRect().height,
						background: style.backgroundColor,
						color: style.color,
						font: style.font,
						padding: style.padding,
						border: style.border,
						gap: style.gap
					};
				});
				if (!reference) reference = appearance;
				expect(appearance).toEqual(reference);
				expect(await bar.evaluate((element) => getComputedStyle(element).position)).toBe(
					sticky ? 'sticky' : 'static'
				);
				expect(
					await bar
						.locator('button:not([type="submit"])')
						.evaluateAll((buttons) =>
							buttons.every((button) => button.getAttribute('type') === 'button')
						)
				).toBe(true);
			}
			expect(
				await page.locator('main').evaluate((element) => element.scrollWidth <= element.clientWidth)
			).toBe(true);
		}
	}

	await showSection(page, 'no-proxy');
	await bypassForm(page).getByLabel('Hosts / CIDRs', { exact: true }).fill('example.test');
	let release!: () => void;
	api.delay.set(
		'PUT /apis/configs/no-proxy',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	const save = bypassForm(page).getByRole('button', { name: 'Save & Apply', exact: true });
	const before = (await save.boundingBox())!.width;
	await save.click();
	await expect(save).toBeDisabled();
	await expect(save).toHaveAttribute('aria-busy', 'true');
	await expect(save.locator('[data-spinner]')).toHaveCount(1);
	// The forms of the other tabs wait too, without a spinner of their own.
	const hiddenAddress = page.locator('form[aria-labelledby="web-ui-heading"]');
	await expect(hiddenAddress.locator('button[type="submit"]')).toBeDisabled();
	await expect(hiddenAddress.locator('[data-spinner]')).toHaveCount(0);
	expect((await save.boundingBox())!.width).toBe(before);
	release();
	await expect(save).toBeEnabled();
	await expect(save.locator('[data-spinner]')).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/no-proxy']);
});

test('sticky save areas end at the scroller edge and hide whatever scrolls beneath them', async ({
	page
}) => {
	// The page-enter animation still moves the form for 180 ms after load; reduced motion removes it.
	await page.emulateMedia({ reducedMotion: 'reduce' });
	const scrollTo = async (fraction: number) => {
		await page.evaluate((part) => {
			const main = document.getElementById('main')!;
			main.scrollTop = Math.round((main.scrollHeight - main.clientHeight) * part);
		}, fraction);
		await page.evaluate(() => new Promise(requestAnimationFrame));
	};
	await page.goto('/');
	for (const theme of ['light', 'dark'] as const) {
		await page.evaluate((value) => localStorage.setItem('jumpway.theme', value), theme);
		for (const viewport of [
			{ width: 1280, height: 800 },
			{ width: 375, height: 812 }
		]) {
			await page.setViewportSize(viewport);
			for (const route of ['rules/office', 'yaml'] as const) {
				const label = `${route} ${viewport.width}x${viewport.height} ${theme}`;
				await page.goto(`/?t=${theme}&w=${viewport.width}&r=${route}#/${route}`);
				await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
				const bar = page.locator('main [data-form-actions]');
				await expect(bar.getByRole('button', { name: 'Save & Apply', exact: true })).toBeVisible();
				// A YAML editor dragged taller than the viewport makes that page scroll as well.
				if (route === 'yaml')
					await page.locator('#yaml-source').evaluate((textarea) => {
						textarea.style.height = '1600px';
					});
				await scrollTo(0.5);
				const geometry = await page.evaluate(() => {
					const main = document.getElementById('main')!;
					const bar = document.querySelector('main [data-form-actions]')!;
					const m = main.getBoundingClientRect();
					const b = bar.getBoundingClientRect();
					const xs = [b.left + 2, (b.left + b.right) / 2, b.right - 2];
					const uncovered: string[] = [];
					for (let y = Math.ceil(b.top) + 1; y < Math.floor(m.bottom); y += 2) {
						for (const x of xs) {
							const hit = document.elementFromPoint(x, y);
							if (!hit?.closest('[data-form-actions]'))
								uncovered.push(`${Math.round(x)},${y}:${hit?.tagName.toLowerCase()}`);
						}
					}
					// Whole pixels inside the bar's edges, so no row straddles its border and the content above.
					const top = Math.ceil(b.top) + 1;
					const left = Math.ceil(b.left) + 1;
					return {
						scrollTop: main.scrollTop,
						scrollable: main.scrollHeight > main.clientHeight,
						barBottom: b.bottom,
						mainBottom: m.bottom,
						background: getComputedStyle(bar).backgroundColor,
						clip: {
							x: left,
							y: top,
							width: Math.floor(b.right) - left - 1,
							height: Math.floor(m.bottom) - top
						},
						uncovered: uncovered.slice(0, 6),
						uncoveredCount: uncovered.length
					};
				});
				expect(geometry.scrollable, label).toBe(true);
				expect(geometry.scrollTop, label).toBeGreaterThan(0);
				expect(geometry.barBottom, label).toBeCloseTo(geometry.mainBottom, 0);
				expect(geometry.uncovered, `${label}: ${geometry.uncoveredCount} points`).toEqual([]);
				expect(geometry.background, label).toMatch(/^rgb\(/);

				// Pixels from the bar's top down to the scroller's edge must not change when everything
				// underneath is painted magenta; the strip right above the bar proves the paint landed.
				const control = { ...geometry.clip, y: geometry.clip.y - 14, height: 10 };
				const plain = await page.screenshot({ clip: geometry.clip, animations: 'disabled' });
				const plainControl = await page.screenshot({ clip: control, animations: 'disabled' });
				const sentinel = await page.addStyleTag({
					content:
						'main form > :not([data-form-actions]), main form > :not([data-form-actions]) * { background: #ff00ff !important; color: #ff00ff !important; border-color: #ff00ff !important; }'
				});
				const painted = await page.screenshot({ clip: geometry.clip, animations: 'disabled' });
				const paintedControl = await page.screenshot({ clip: control, animations: 'disabled' });
				await sentinel.evaluate((node) => node.parentNode?.removeChild(node));
				expect(plainControl.equals(paintedControl), `${label}: sentinel not painted`).toBe(false);
				expect(plain.equals(painted), `${label}: content shows through the save area`).toBe(true);
				const shot = test
					.info()
					.outputPath(`${route.replace(/\W+/g, '-')}-${viewport.width}-${theme}.png`);
				await page.screenshot({ path: shot, animations: 'disabled' });

				// At the end of the page the bar sits in normal flow: nothing under it, padding kept.
				await scrollTo(1);
				const tail = await page.evaluate(() => {
					const main = document.getElementById('main')!;
					const bar = document.querySelector('main [data-form-actions]')!;
					const b = bar.getBoundingClientRect();
					const previous = bar.previousElementSibling!.getBoundingClientRect();
					return {
						gap: main.getBoundingClientRect().bottom - b.bottom,
						overlap: previous.bottom - b.top
					};
				});
				expect(tail.overlap, label).toBeLessThan(1);
				expect(tail.gap, label).toBeGreaterThanOrEqual(16);
			}
		}
	}
});

test('#/settings: each form keeps its own draft; no-proxy lines are cleaned; a bad port never reaches the API', async ({
	page,
	api
}) => {
	await page.goto('/#/settings');
	await expect(heading(page)).toHaveText('Web UI');
	await expect(page).toHaveTitle('Web UI · JumpWay');
	const host = addressForm(page).getByLabel('Host', { exact: true });
	const port = addressForm(page).getByLabel('Port', { exact: true });
	const list = bypassForm(page).getByLabel('Hosts / CIDRs', { exact: true });
	await expect(host).toHaveValue('127.0.0.1');
	await expect(port).toHaveValue('1088');
	await showSection(page, 'no-proxy');
	await expect(list).toHaveValue(noProxyFixture.list!.join('\n'));
	await expect(
		bypassForm(page).getByLabel('From environment variables', { exact: true })
	).toHaveValue('NO_PROXY\nno_proxy');
	await expect(bypassForm(page).getByLabel('From files or URLs', { exact: true })).toHaveValue('');
	await showSection(page, 'web-ui');
	await expect(unsaved(addressForm(page))).toHaveCount(0);
	await expect(unsaved(bypassForm(page))).toHaveCount(0);

	await port.fill('70000');
	await addressForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(port).toBeFocused();
	await expect(
		addressForm(page).getByText('Port must be a whole number between 0 and 65535.')
	).toBeVisible();
	expect(api.writes).toEqual([]);

	// The preview's own port: a save that is not a move.
	await port.fill('4173');
	await expect(unsaved(addressForm(page))).toBeVisible();
	await expect(unsaved(bypassForm(page))).toHaveCount(0);
	await showSection(page, 'no-proxy');
	await list.fill(' example.test \n\n10.0.0.0/8\n');
	await expect(unsaved(bypassForm(page))).toBeVisible();

	await bypassForm(page).getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(bypassForm(page))).toHaveCount(0);
	expect(api.writes).toEqual([
		{
			method: 'PUT',
			path: '/apis/configs/no-proxy',
			body: {
				list: ['example.test', '10.0.0.0/8'],
				from_env: ['NO_PROXY', 'no_proxy'],
				from_file: []
			}
		}
	]);
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
	await expect(list).toHaveValue(' example.test \n\n10.0.0.0/8\n');
	await showSection(page, 'web-ui');
	await expect(unsaved(addressForm(page))).toBeVisible();
	await expect(port).toHaveValue('4173');

	await port.focus();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(addressForm(page))).toHaveCount(0);
	expect(writes(api)).toEqual(['PUT /apis/configs/no-proxy', 'PUT /apis/configs/web-ui']);
	expect(api.writes[1].body).toEqual({ host: '127.0.0.1', port: 4173 });
	await expect(notice(page)).toHaveCount(0);
	expect(api.requests.filter((entry) => entry === 'GET /apis/configs/web-ui')).toHaveLength(1);
});

// Like a real deployment, the status reports the origin this page is served from; the fixture's
// 127.0.0.1:1088 would otherwise read as a move after every YAML save.
const servedFromHere = (api: MockApi) => {
	api.status.address = '127.0.0.1:4173';
};

test('#/yaml shows the file verbatim; Ctrl+S saves it and re-reads the stored text', async ({
	page,
	api
}) => {
	servedFromHere(api);
	await page.goto('/#/yaml');
	await expect(heading(page)).toHaveText('Config File');
	await expect(page).toHaveTitle('Config File · JumpWay');
	const source = page.getByLabel('Configuration YAML', { exact: true });
	await expect(source).toHaveValue(rawFixture.yaml);
	await expect(source).toHaveAttribute('spellcheck', 'false');
	await expect(unsaved(yamlForm(page))).toHaveCount(0);

	const edited = rawFixture.yaml + '# trailing note\n';
	await source.fill(edited);
	await expect(unsaved(yamlForm(page))).toBeVisible();
	await page.keyboard.press('ControlOrMeta+s');
	await expect(unsaved(yamlForm(page))).toHaveCount(0);
	expect(api.writes).toEqual([
		{ method: 'PUT', path: '/apis/configs/raw', body: { yaml: edited } }
	]);
	expect(api.raw.yaml).toBe(edited);
	await expect(source).toHaveValue(edited);
	await expect(toast(page, 'Saved and applied.')).toBeVisible();
	await expect
		.poll(() => api.requests.filter((entry) => entry === 'GET /apis/configs/raw'))
		.toHaveLength(2);
	await expect(notice(page)).toHaveCount(0);
});

test('YAML reload asks only when dirty; cancel keeps the draft without a request; confirm restores the file', async ({
	page,
	api
}) => {
	await page.goto('/#/yaml');
	const source = page.getByLabel('Configuration YAML', { exact: true });
	await expect(source).toHaveValue(rawFixture.yaml);
	const reads = () => api.requests.filter((entry) => entry === 'GET /apis/configs/raw').length;

	await page.getByRole('button', { name: 'Reload from disk' }).click();
	await expect(toast(page, 'Reloaded from disk.')).toBeVisible();
	await expect(confirmDialog(page)).toHaveCount(0);
	expect(reads()).toBe(2);

	await source.fill('rules: []\n');
	await page.getByRole('button', { name: 'Reload from disk' }).click();
	await expect(confirmDialog(page)).toContainText('Reload from disk and discard unsaved changes?');
	await confirmDialog(page).getByRole('button', { name: 'Cancel' }).click();
	await expect(confirmDialog(page)).toHaveCount(0);
	await expect(source).toHaveValue('rules: []\n');
	await expect(unsaved(yamlForm(page))).toBeVisible();
	expect(reads()).toBe(2);

	await page.getByRole('button', { name: 'Reload from disk' }).click();
	await confirmDialog(page).getByRole('button', { name: 'Reload from disk' }).click();
	await expect(source).toHaveValue(rawFixture.yaml);
	await expect(unsaved(yamlForm(page))).toHaveCount(0);
	expect(reads()).toBe(3);
	expect(api.writes).toEqual([]);
});

test('YAML: a 400 keeps the text dirty; "saved, but" cleans it with a warning; a failed re-read keeps the saved text', async ({
	page,
	api,
	failures
}) => {
	failures.allow = expectedFailure;
	servedFromHere(api);
	await page.goto('/#/yaml');
	const source = page.getByLabel('Configuration YAML', { exact: true });
	await expect(source).toHaveValue(rawFixture.yaml);

	// The server validates; an empty document is its own 400.
	await source.fill('');
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(yamlForm(page).getByRole('alert')).toContainText('config is empty');
	await expect(unsaved(yamlForm(page))).toBeVisible();

	api.fail.set(
		'PUT /apis/configs/raw',
		'yaml: line 3: mapping values are not allowed in this context'
	);
	await source.fill('web_ui: [\n');
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(yamlForm(page).getByRole('alert')).toContainText(
		'yaml: line 3: mapping values are not allowed in this context'
	);
	await expect(unsaved(yamlForm(page))).toBeVisible();
	await expect(source).toHaveValue('web_ui: [\n');
	await expect(toast(page, 'Saved and applied.')).toHaveCount(0);

	api.fail.set('PUT /apis/configs/raw', 'saved, but reload failed: bind: address already in use');
	api.fail.set('GET /apis/configs/raw', 'store is locked');
	await source.fill('rules: []\n');
	await page.getByRole('button', { name: 'Save & Apply' }).click();
	await expect(unsaved(yamlForm(page))).toHaveCount(0);
	await expect(
		warning(page, 'saved, but reload failed: bind: address already in use')
	).toBeVisible();
	await expect(yamlForm(page).getByRole('alert')).toContainText('store is locked');
	await expect(source).toHaveValue('rules: []\n');
	expect(api.raw.yaml).toBe('rules: []\n');
});

test.describe('screenshots', { tag: '@screenshots' }, () => {
	const shoot = async (page: Page, name: string) => {
		const path = test.info().outputPath(name + '.png');
		await page.screenshot({ path, fullPage: true, animations: 'disabled' });
		test.info().attach(name, { path, contentType: 'image/png' });
		const overflow = await page.evaluate(() => ({
			scrollWidth: document.getElementById('main')!.scrollWidth,
			clientWidth: document.getElementById('main')!.clientWidth
		}));
		expect(overflow.scrollWidth, name).toBeLessThanOrEqual(overflow.clientWidth);
	};

	test('desktop settings in en and YAML in zh', async ({ page }) => {
		await page.setViewportSize({ width: 1280, height: 800 });
		await page.goto('/#/settings');
		await expect(addressForm(page).getByLabel('Port', { exact: true })).toHaveValue('1088');
		await shoot(page, 'desktop-settings-en');
		await page.goto('/?lang=zh#/yaml');
		await expect(page.getByLabel('YAML 配置', { exact: true })).toHaveValue(rawFixture.yaml);
		await shoot(page, 'desktop-yaml-zh');
	});

	test('mobile settings in zh and YAML in en', async ({ page }) => {
		await page.setViewportSize({ width: 375, height: 812 });
		await page.goto('/?lang=zh#/settings');
		await expect(addressForm(page).getByLabel('端口', { exact: true })).toHaveValue('1088');
		await shoot(page, 'mobile-settings-zh');
		await page.goto('/#/yaml');
		await expect(page.getByLabel('Configuration YAML', { exact: true })).toHaveValue(
			rawFixture.yaml
		);
		await shoot(page, 'mobile-yaml-en');
	});
});
