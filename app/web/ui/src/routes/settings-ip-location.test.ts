import { flushSync } from 'svelte';
import { expect, test, vi } from 'vitest';
import { router } from '../lib/router.svelte';
import { settingsRoute } from '../lib/routes';
import type { IPLocation } from '../lib/types';
import {
	badge,
	button,
	click,
	field,
	render,
	requested,
	settle,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// IP location form.

let target: HTMLElement;
let ipLocation: IPLocation;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get ipLocation() {
		return ipLocation;
	},
	set ipLocation(value) {
		ipLocation = value;
	}
});

test('IP location: sources grouped by provider, defaults saved as empty fields, a custom interval kept', async () => {
	ipLocation = { update_interval: '36h' };
	await render('#/settings');
	const form = () => target.querySelector('form[aria-labelledby="ip-location-heading"]')!;
	const select = (id: string) => field(id) as unknown as HTMLSelectElement;
	const choose = (id: string, value: string) => {
		select(id).value = value;
		select(id).dispatchEvent(new Event('change', { bubbles: true }));
		flushSync();
	};
	const toggle = form().querySelector<HTMLInputElement>('input[role="switch"]')!;

	// Where the databases are stored ends the form's description.
	expect(form().getAttribute('aria-describedby')).toBe('ip-location-heading-help');
	expect(target.querySelector('#ip-location-heading-help')?.textContent).toMatch(
		/ Stored in \/home\/alice\/\.jumpway\/cache\/iplocation-downloads$/
	);
	expect(toggle.checked).toBe(true);
	expect(select('ip-location-country').value).toBe('sapics-geolite2-country');
	expect(select('ip-location-asn').value).toBe('sapics-origin-asn');
	expect(
		Array.from(select('ip-location-country').querySelectorAll('optgroup')).map((group) => [
			group.label,
			Array.from(group.querySelectorAll('option')).map((option) => option.textContent?.trim())
		])
	).toEqual([
		['iptoasn', ['iptoasn-ip2asn-country']],
		['sapics', ['sapics-dbip-city', 'sapics-geolite2-country (default)', 'sapics-server-country']],
		['tdulcet', ['tdulcet-geolite2-zh-cn-city']]
	]);
	expect(
		Array.from(select('ip-location-interval').options).map((option) => [
			option.value,
			option.textContent?.trim()
		])
	).toEqual([
		['', "Follow each database's schedule"],
		['6h', 'Every 6 hours'],
		['12h', 'Every 12 hours'],
		['24h', 'Daily'],
		['72h', 'Every 3 days'],
		['168h', 'Weekly'],
		['720h', 'Every 30 days'],
		['36h', '36h']
	]);
	expect(select('ip-location-interval').value).toBe('36h');
	expect(badge(form())).toBeNull();

	choose('ip-location-country', 'sapics-dbip-city');
	choose('ip-location-interval', '24h');
	expect(badge(form())).toBe('Unsaved changes');
	click(button('Save & Apply', form()));
	await settle();
	expect(writes()).toEqual([
		{
			method: 'PUT',
			url: '/apis/configs/ip-location',
			body: { country_source: 'sapics-dbip-city', update_interval: '24h' }
		}
	]);
	expect(badge(form())).toBeNull();

	// Back to the defaults, and turned off: the selects keep their values but are disabled.
	choose('ip-location-country', 'sapics-geolite2-country');
	choose('ip-location-interval', '');
	toggle.click();
	flushSync();
	expect(select('ip-location-asn').disabled).toBe(true);
	click(button('Save & Apply', form()));
	await settle();
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/ip-location',
		body: { disabled: true }
	});
});

test('IP location: the databases are polled while the section is shown, not behind another', async () => {
	const polls = () => requested('GET /apis/geo/status');
	await render(settingsRoute('udp'));
	await vi.advanceTimersByTimeAsync(10_000);
	expect(polls()).toBe(0);

	await router.navigate(settingsRoute('ip-location'));
	await settle();
	expect(polls()).toBe(1);
	await vi.advanceTimersByTimeAsync(3_000);
	expect(polls()).toBe(2);

	await router.navigate(settingsRoute('dns'));
	await vi.advanceTimersByTimeAsync(10_000);
	expect(polls()).toBe(2);
});
