import { expect, test } from 'vitest';
import { rawFixture, webUIFixture } from '../../e2e/fixtures/api';
import { field, render, settle, useSettingsHarness } from '../test/settingsHarness';

// Loading skeletons of the settings and YAML pages.

let target: HTMLElement;
let delay: Map<string, Promise<void>>;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get delay() {
		return delay;
	},
	set delay(value) {
		delay = value;
	}
});

const loadingAnnounced = (root: ParentNode) =>
	Array.from(root.querySelectorAll('.sr-only')).some(
		(element) => element.textContent?.trim() === 'Loading...'
	);
const skeletons = () => target.querySelectorAll('main [data-skeleton]');
const busyWrapper = () => target.querySelector<HTMLElement>('main [aria-busy="true"]');

test('the settings show field skeletons behind a busy wrapper until every read answers', async () => {
	let release!: () => void;
	delay.set(
		'GET /apis/configs/no-proxy',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await render('#/settings');
	expect(target.querySelector('main form')).toBeNull();
	const wrapper = busyWrapper();
	expect(wrapper).not.toBeNull();
	expect(loadingAnnounced(wrapper!)).toBe(true);
	const bars = Array.from(wrapper!.querySelectorAll('[data-skeleton]'));
	expect(bars.length).toBeGreaterThanOrEqual(4);
	expect(bars.every((bar) => bar.getAttribute('aria-hidden') === 'true')).toBe(true);
	expect(wrapper!.querySelectorAll('.band')).toHaveLength(1);
	release();
	await settle();
	expect(skeletons()).toHaveLength(0);
	expect(busyWrapper()).toBeNull();
	expect(loadingAnnounced(target)).toBe(false);
	expect(field('web-ui-host').value).toBe(webUIFixture.host);
	expect(target.querySelectorAll('main form')).toHaveLength(15);
});

test('the YAML page shows a label, a tall block and a button-sized block until the file answers', async () => {
	let release!: () => void;
	delay.set(
		'GET /apis/configs/raw',
		new Promise<void>((resolve) => {
			release = resolve;
		})
	);
	await render('#/yaml');
	expect(target.querySelector('main form')).toBeNull();
	const wrapper = busyWrapper();
	expect(wrapper).not.toBeNull();
	expect(loadingAnnounced(wrapper!)).toBe(true);
	const bars = Array.from(wrapper!.querySelectorAll<HTMLElement>('[data-skeleton]'));
	expect(bars).toHaveLength(3);
	expect(bars.map((bar) => bar.classList.contains('w-full'))).toEqual([false, true, false]);
	expect(bars[1].className).toContain('min-h-[60vh]');
	release();
	await settle();
	expect(skeletons()).toHaveLength(0);
	expect(busyWrapper()).toBeNull();
	expect(field('yaml-source').value).toBe(rawFixture.yaml);
});
