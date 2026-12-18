import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { rulesFixture, snapshotFixture, statusFixture } from '../e2e/fixtures/api';
import App from './App.svelte';
import { i18n } from './lib/i18n.svelte';
import { toasts } from './lib/toast.svelte';
import { trend } from './lib/trend.svelte';
import type { Rule, Snapshot, Status } from './lib/types';
import { type Call, click, overviewQueries, settle, stubOverviewApi } from './test/overviewHarness';

// The language JumpWay keeps, which the tray and the web UI show alike and either changes.

let target: HTMLElement;
let app: ReturnType<typeof mount> | null = null;
let rules: Rule[];
let runtime: Status;
let snapshot: Snapshot;
let calls: Call[];
let fail: Map<string, string>;

function stubApi() {
	rules = structuredClone(rulesFixture);
	runtime = structuredClone(statusFixture);
	runtime.language = { current: 'en', system: 'en' };
	snapshot = structuredClone(snapshotFixture);
	calls = [];
	fail = new Map();
	stubOverviewApi(() => ({
		rules,
		runtime,
		snapshot,
		calls,
		fail,
		delay: new Map(),
		lost: new Set()
	}));
}

const { toastTexts } = overviewQueries(() => target);
const heading = () => target.querySelector('main h1')?.textContent?.trim();
const button = (label: string) =>
	target.querySelector<HTMLButtonElement>(`aside [role="group"] button[aria-label="${label}"]`);
const pressed = () =>
	Array.from(target.querySelectorAll('aside [role="group"]')[0].querySelectorAll('button'))
		.filter((element) => element.getAttribute('aria-pressed') === 'true')
		.map((element) => element.getAttribute('aria-label'));
const writes = () => calls.filter((call) => call.method === 'PUT');

async function render(path = '/') {
	history.replaceState(null, '', path);
	target = document.body.appendChild(document.createElement('div'));
	app = mount(App, { target });
	flushSync();
	await settle();
	flushSync();
}

async function press(label: string) {
	click(button(label));
	await settle();
	flushSync();
}

beforeEach(() => {
	vi.useFakeTimers();
	stubApi();
});

afterEach(() => {
	if (app) unmount(app);
	app = null;
	target?.remove();
	toasts.clear();
	trend.reset();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
	localStorage.clear();
	i18n.dispose();
	document.body.innerHTML = '';
});

test('the page shows the language of the tray, and keeps it for the next load', async () => {
	runtime.language = { current: 'zh', setting: 'zh', system: 'en' };
	await render();
	expect(heading()).toBe('\u89c4\u5219');
	expect(document.documentElement.lang).toBe('zh-CN');
	expect(localStorage.getItem('jumpway.lang')).toBe('zh');
	expect(pressed()).toEqual(['\u4e2d\u6587']);
});

test('the system choice is offered as the tray offers it, named with the language it stands for', async () => {
	runtime.language = { current: 'zh', system: 'zh' };
	await render();
	expect(heading()).toBe('\u89c4\u5219');
	expect(pressed()).toEqual(['\u8ddf\u968f\u7cfb\u7edf\uff08\u4e2d\u6587\uff09']);
});

test('the switch saves the language in JumpWay for the tray to follow, the system choice too', async () => {
	await render();
	expect(pressed()).toEqual(['Follow system (English)']);
	await press('\u4e2d\u6587');
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/language', body: { language: 'zh' } }
	]);
	expect(heading()).toBe('\u89c4\u5219');
	expect(pressed()).toEqual(['\u4e2d\u6587']);

	await press('\u8ddf\u968f\u7cfb\u7edf\uff08English\uff09');
	expect(writes().at(-1)).toEqual({
		method: 'PUT',
		url: '/apis/configs/language',
		body: { language: '' }
	});
	expect(heading()).toBe('Rules');
	expect(pressed()).toEqual(['Follow system (English)']);
});

test('a language chosen in the tray shows with the next status', async () => {
	await render();
	expect(heading()).toBe('Rules');
	runtime.language = { current: 'zh', setting: 'zh', system: 'en' };
	await vi.advanceTimersByTimeAsync(5_000);
	flushSync();
	expect(heading()).toBe('\u89c4\u5219');
	expect(pressed()).toEqual(['\u4e2d\u6587']);
});

test('?lang= pins the page, which the switch still saves', async () => {
	runtime.language = { current: 'zh', setting: 'zh', system: 'en' };
	await render('/?lang=en#/');
	expect(heading()).toBe('Rules');
	expect(pressed()).toEqual(['English']);
	await press('\u4e2d\u6587');
	expect(location.search).toBe('?lang=zh');
	expect(writes()).toEqual([
		{ method: 'PUT', url: '/apis/configs/language', body: { language: 'zh' } }
	]);
	// The system choice lets JumpWay's language apply again.
	await press('\u8ddf\u968f\u7cfb\u7edf\uff08English\uff09');
	expect(location.search).toBe('');
	expect(heading()).toBe('Rules');
});

test('a language JumpWay could not save is told, and its own comes back', async () => {
	fail.set('PUT /apis/configs/language', 'open config.yaml: permission denied');
	await render();
	await press('\u4e2d\u6587');
	// Told in the language chosen, which the page showed meanwhile.
	expect(toastTexts('alert')).toEqual([
		'\u65e0\u6cd5\u4fdd\u5b58\u8bed\u8a00\uff1aopen config.yaml: permission denied'
	]);
	expect(heading()).toBe('Rules');
	expect(pressed()).toEqual(['Follow system (English)']);
});

test('without the language from JumpWay the switch is the page\u2019s own, with no system choice', async () => {
	delete runtime.language;
	await render();
	expect(button('Follow system (English)')).toBeNull();
	await press('\u4e2d\u6587');
	expect(writes()).toEqual([]);
	expect(heading()).toBe('\u89c4\u5219');
	expect(localStorage.getItem('jumpway.lang')).toBe('zh');
});
