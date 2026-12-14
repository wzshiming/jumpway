import { afterEach, beforeEach, expect, test } from 'vitest';
import { processesFixture } from '../../e2e/fixtures/api';
import { i18n } from './i18n.svelte';
import {
	DEFAULT_PROCESS_SORT,
	binaryName,
	filterProcesses,
	processFilterLabel,
	processRoutes,
	socketProtocol,
	sortProcesses
} from './processes';
import { list, type ProcessEntry } from './types';

const all = (): ProcessEntry[] => list(structuredClone(processesFixture).processes);
const names = (processes: ProcessEntry[]) => processes.map((process) => process.name);

beforeEach(() => {
	history.replaceState(null, '', '/');
	localStorage.clear();
	i18n.init();
});

afterEach(() => {
	i18n.dispose();
});

test('a route filter keeps the processes with a socket on that route', () => {
	expect(names(filterProcesses(all(), '', '', 'en'))).toEqual([
		'jumpway',
		'curl',
		'electron-app',
		'nginx'
	]);
	expect(names(filterProcesses(all(), 'direct', '', 'en'))).toEqual(['electron-app']);
	expect(names(filterProcesses(all(), 'proxied', '', 'en'))).toEqual(['curl']);
	expect(names(filterProcesses(all(), 'listen', '', 'en'))).toEqual([
		'jumpway',
		'electron-app',
		'nginx'
	]);
});

test('the search matches the process and its sockets: PID, path, user, addresses, rule and target', () => {
	const search = (query: string) => names(filterProcesses(all(), '', query, 'en'));
	expect(search('5100')).toEqual(['electron-app']);
	expect(search('Frameworks/Electron')).toEqual(['electron-app']);
	expect(search('198.51.100.53')).toEqual(['electron-app']);
	expect(search('example.com')).toEqual(['curl']);
	expect(search('office')).toEqual(['curl']);
	expect(search('6379')).toEqual(['nginx']);
	expect(search('no such thing')).toEqual([]);
	expect(names(filterProcesses(all(), 'direct', 'curl', 'en'))).toEqual([]);
});

test('JumpWay stays first in either direction; other keys sort with name and PID as tie-breakers', () => {
	const sorted = (key: typeof DEFAULT_PROCESS_SORT.key, direction: 'ascending' | 'descending') =>
		names(sortProcesses(all(), { key, direction }, 'en'));
	expect(sorted('name', 'ascending')).toEqual(['jumpway', 'curl', 'electron-app', 'nginx']);
	expect(sorted('name', 'descending')).toEqual(['jumpway', 'nginx', 'electron-app', 'curl']);
	expect(sorted('pid', 'ascending')).toEqual(['jumpway', 'nginx', 'curl', 'electron-app']);
	expect(sorted('direct', 'descending')).toEqual(['jumpway', 'electron-app', 'curl', 'nginx']);
	expect(sorted('proxied', 'descending')).toEqual(['jumpway', 'curl', 'electron-app', 'nginx']);
	expect(sorted('sockets', 'descending')).toEqual(['jumpway', 'electron-app', 'nginx', 'curl']);
});

test('routes, protocols and filter labels', () => {
	const [jumpway, curl, app] = all();
	expect(processRoutes(jumpway)).toEqual(['listen', 'self']);
	expect(processRoutes(curl)).toEqual(['proxied']);
	expect(processRoutes(app)).toEqual(['direct', 'listen']);
	expect(list(app.sockets).map(socketProtocol)).toEqual(['TCPv6', 'UDP', 'UDP']);
	expect(processFilterLabel('')).toBe('All processes');
	expect(processFilterLabel('direct')).toBe('Bypassing JumpWay');
});

test('binaryName keeps the file name of a Unix or Windows path', () => {
	expect(binaryName('/usr/bin/curl')).toBe('curl');
	expect(binaryName('C:\\Program Files\\App\\app.exe')).toBe('app.exe');
	expect(binaryName('curl')).toBe('curl');
});
