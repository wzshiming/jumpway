import { flushSync } from 'svelte';
import { expect, test } from 'vitest';
import { rulesFixture } from '../../e2e/fixtures/api';
import { DOWNLOAD_DIRECT } from '../lib/downloads';
import { router } from '../lib/router.svelte';
import { settingsRoute } from '../lib/routes';
import type { DefaultSettings, DNS, IPLocation, Rule } from '../lib/types';
import {
	badge,
	button,
	click,
	field,
	render,
	resetButtons,
	settings,
	settle,
	shortcut,
	useSettingsHarness,
	writes
} from '../test/settingsHarness';

// Defaults form, of GET/PUT /default-settings, and what follows it: the IP location databases and the hosts files of
// the DNS. Not the defaults of the absent fields of the settings, see settings-defaults.test.ts.

let target: HTMLElement;
let rules: Rule[];
let defaultSettings: DefaultSettings;
let ipLocation: IPLocation;
let dns: DNS;

useSettingsHarness({
	get target() {
		return target;
	},
	set target(value) {
		target = value;
	},
	get rules() {
		return rules;
	},
	set rules(value) {
		rules = value;
	},
	get defaultSettings() {
		return defaultSettings;
	},
	set defaultSettings(value) {
		defaultSettings = value;
	},
	get ipLocation() {
		return ipLocation;
	},
	set ipLocation(value) {
		ipLocation = value;
	},
	get dns() {
		return dns;
	},
	set dns(value) {
		dns = value;
	}
});

const form = (section: string) =>
	target.querySelector<HTMLFormElement>(`form[aria-labelledby="${section}-heading"]`)!;
const select = (id: string) => field(id) as unknown as HTMLSelectElement;
const options = (element: HTMLSelectElement) =>
	Array.from(element.options).map((option) => [option.value, option.textContent?.trim()]);
const choose = (element: HTMLSelectElement, value: string) => {
	element.value = value;
	element.dispatchEvent(new Event('change', { bubbles: true }));
	flushSync();
};
// A select of the first hosts file of the DNS: "-download" or "-interval".
const hostsFile = (suffix: string) =>
	form('dns').querySelector<HTMLSelectElement>(`[data-hosts-files] select[id$="${suffix}"]`)!;
const firstOption = (element: HTMLSelectElement) => element.options[0].textContent?.trim();

test('Defaults: the saved defaults load, the downloads choosing among the proxy rules, and a save changes the default the IP location and the hosts files show, without a reload', async () => {
	rules = structuredClone(rulesFixture);
	defaultSettings = { download_rule: 'office', update_interval: '12h' };
	dns = {
		groups: [
			{ name: 'main', servers: ['1.1.1.1'], hosts_files: [{ url: 'https://hosts.example/list' }] }
		]
	};
	await render(settingsRoute('defaults'));
	expect(target.querySelector('h1')?.textContent).toBe('Defaults');
	expect(target.querySelector('#defaults-heading-help')?.textContent).toMatch(
		/What the items left on Default follow\./
	);
	const download = select('defaults-download');
	expect(download.value).toBe('office');
	// Only proxy rules carry downloads; there is no default to follow here.
	expect(options(download)).toEqual([
		['', 'Directly'],
		['office', 'Through rule office'],
		['lab', 'Through rule lab']
	]);
	// What follows each field is told in its hint.
	expect(target.querySelector('#defaults-download-hint')?.textContent).toMatch(
		/^Followed by the IP location databases, list-source URLs and DNS hosts-file URLs that choose no rule of their own\./
	);
	const interval = select('defaults-interval');
	expect(interval.value).toBe('12h');
	expect(options(interval)).toEqual([
		['', 'Every day'],
		['1h', 'Every hour'],
		['6h', 'Every 6 hours'],
		['12h', 'Every 12 hours'],
		['72h', 'Every 3 days'],
		['168h', 'Weekly']
	]);
	expect(target.querySelector('#defaults-interval-hint')?.textContent).toMatch(
		/list-source URLs and DNS hosts-file URLs that set no interval of their own\. The IP location databases keep their own schedule\./
	);
	expect(resetButtons(form('defaults'))).toEqual([
		'Reset Download through to its default',
		'Reset Update interval to its default'
	]);

	// What chooses no way and no interval of its own names those it follows.
	const ipLocationDownload = select('ip-location-download');
	expect(ipLocationDownload.value).toBe('');
	expect(options(ipLocationDownload).slice(0, 3)).toEqual([
		['', 'Default (through rule office)'],
		[DOWNLOAD_DIRECT, 'Directly'],
		['office', 'Through rule office']
	]);
	expect(hostsFile('-download').value).toBe('');
	expect(firstOption(hostsFile('-download'))).toBe('Default (through rule office)');
	expect(hostsFile('-interval').value).toBe('');
	expect(options(hostsFile('-interval'))).toEqual([
		['', 'Default (every 12 hours)'],
		['1h', 'Every hour'],
		['6h', 'Every 6 hours'],
		['12h', 'Every 12 hours'],
		['24h', 'Every day'],
		['72h', 'Every 3 days'],
		['168h', 'Weekly']
	]);
	// The IP location databases keep their own schedule.
	expect(firstOption(select('ip-location-interval'))).toBe("Follow each database's schedule");

	choose(download, '');
	choose(interval, '');
	expect(badge(form('defaults'))).toBe('Unsaved changes');
	click(button('Save & Apply', form('defaults')));
	await settle();
	// Empty fields are left out.
	expect(writes()).toEqual([{ method: 'PUT', url: '/apis/configs/default-settings', body: {} }]);
	expect(badge(form('defaults'))).toBeNull();
	expect(resetButtons(form('defaults'))).toEqual([]);
	expect(firstOption(ipLocationDownload)).toBe('Default (directly)');
	expect(firstOption(hostsFile('-download'))).toBe('Default (directly)');
	expect(firstOption(hostsFile('-interval'))).toBe('Default (every day)');
	// The others are not edited by it.
	expect(badge(form('ip-location'))).toBeNull();
	expect(badge(form('dns'))).toBeNull();

	// Ctrl+S saves it as the only dirty form.
	choose(download, 'lab');
	choose(interval, '168h');
	await shortcut();
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/default-settings',
		body: { download_rule: 'lab', update_interval: '168h' }
	});
	await router.navigate(settingsRoute('ip-location'));
	await settle();
	expect(firstOption(ipLocationDownload)).toBe('Default (through rule lab)');
	expect(firstOption(hostsFile('-interval'))).toBe('Default (weekly)');
});

test('Defaults: a saved rule that is no proxy rule now and a saved interval none offered stay selectable, and a refused save keeps the draft', async () => {
	rules = structuredClone(rulesFixture);
	defaultSettings = { download_rule: 'gone', update_interval: '90m' };
	dns = {
		groups: [
			{ name: 'main', servers: ['1.1.1.1'], hosts_files: [{ url: 'https://hosts.example/list' }] }
		]
	};
	await render(settingsRoute('defaults'));
	const download = select('defaults-download');
	expect(download.value).toBe('gone');
	expect(options(download)).toEqual([
		['', 'Directly'],
		['gone', 'Through rule gone'],
		['office', 'Through rule office'],
		['lab', 'Through rule lab']
	]);
	const interval = select('defaults-interval');
	expect(interval.value).toBe('90m');
	expect(options(interval).at(-1)).toEqual(['90m', '90m']);
	expect(options(select('ip-location-download')).slice(0, 3)).toEqual([
		['', 'Default (through rule gone)'],
		[DOWNLOAD_DIRECT, 'Directly'],
		['office', 'Through rule office']
	]);
	expect(firstOption(hostsFile('-interval'))).toBe('Default (90m)');

	const refusal = 'open /home/alice/.jumpway/config.yaml: permission denied';
	settings.fail.set('PUT /apis/configs/default-settings', refusal);
	choose(download, 'office');
	choose(interval, '6h');
	click(button('Save & Apply', form('defaults')));
	await settle();
	expect(form('defaults').querySelector('[role="alert"]')?.textContent).toContain(refusal);
	expect(download.value).toBe('office');
	expect(interval.value).toBe('6h');
	expect(badge(form('defaults'))).toBe('Unsaved changes');
	// What follows the defaults still follows those saved.
	expect(firstOption(select('ip-location-download'))).toBe('Default (through rule gone)');
	expect(firstOption(hostsFile('-interval'))).toBe('Default (90m)');
});

test('IP location: the databases follow the default, or download directly or through a rule of their own', async () => {
	rules = structuredClone(rulesFixture);
	ipLocation = { download_direct: true };
	await render(settingsRoute('ip-location'));
	const download = select('ip-location-download');
	expect(download.value).toBe(DOWNLOAD_DIRECT);
	expect(options(download).slice(0, 3)).toEqual([
		['', 'Default (directly)'],
		[DOWNLOAD_DIRECT, 'Directly'],
		['office', 'Through rule office']
	]);
	// A choice of their own is a change from the default, which the reset puts back.
	expect(resetButtons(form('ip-location'))).toEqual(['Reset Download through to its default']);

	const save = async (value: string) => {
		choose(download, value);
		click(button('Save & Apply', form('ip-location')));
		await settle();
		return writes().at(-1);
	};
	expect(await save('office')).toEqual({
		method: 'PUT',
		url: '/apis/configs/ip-location',
		body: { download_rule: 'office' }
	});
	expect(await save('')).toEqual({ method: 'PUT', url: '/apis/configs/ip-location', body: {} });
	expect(resetButtons(form('ip-location'))).toEqual([]);
	expect(await save(DOWNLOAD_DIRECT)).toEqual({
		method: 'PUT',
		url: '/apis/configs/ip-location',
		body: { download_direct: true }
	});
});

test('the three downloads that choose their way share one label, one hint and one wording of their options', async () => {
	rules = structuredClone(rulesFixture);
	dns = {
		groups: [
			{ name: 'main', servers: ['1.1.1.1'], hosts_files: [{ url: 'https://hosts.example/list' }] }
		]
	};
	await render(settingsRoute('dns'));
	const label = (element: HTMLSelectElement) =>
		target.querySelector(`label[for="${element.id}"]`)?.textContent?.trim();
	const hint = (element: HTMLSelectElement) =>
		document.getElementById(element.getAttribute('aria-describedby') ?? '')?.textContent?.trim();
	const ipLocationDownload = select('ip-location-download');
	for (const element of [ipLocationDownload, hostsFile('-download')]) {
		expect(label(element)).toBe('Download through');
		expect(hint(element)).toBe(
			"Through a rule, its forward way with its routes carries the download, even if the rule is not running, and the traffic counts as the rule's. Directly honors HTTP(S)_PROXY. Default follows Settings › Defaults."
		);
		expect(
			options(element)
				.slice(0, 3)
				.map(([, text]) => text)
		).toEqual(['Default (directly)', 'Directly', 'Through rule office']);
	}
	// The DNS asks through a rule in its own words.
	const via = form('dns').querySelector<HTMLSelectElement>('select[id$="-via"]')!;
	expect(options(via).map(([, text]) => text)).toContain('Rule office');
});
