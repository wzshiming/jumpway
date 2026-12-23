import { expect, test } from 'vitest';
import embedded from '../../../../../settings/config.yaml?raw';
import { DEFAULT_NO_PROXY, DEFAULT_WEB_UI } from './settings';

// The list items of `key:` under `section:` in the embedded config, which is simple enough to read by lines.
function items(section: string, key: string): string[] {
	const lines = embedded.split('\n');
	const start = lines.findIndex((line) => line === section + ':');
	const values: string[] = [];
	let inside = false;
	for (const line of lines.slice(start + 1)) {
		if (/^\S/.test(line)) break;
		if (line.trim() === key + ':') {
			inside = true;
			continue;
		}
		const item = /^\s+- (.+)$/.exec(line);
		// A quoted item, such as "*.local", which YAML would read as an alias unquoted.
		if (inside && item) values.push(item[1].trim().replace(/^(["'])(.*)\1$/, '$2'));
		else if (inside && line.trim()) break;
	}
	return values;
}

test('the reset defaults of the web UI address and no-proxy lists are those of the embedded config', () => {
	expect(embedded).toMatch(
		new RegExp(`web_ui:\\n  host: ${DEFAULT_WEB_UI.host}\\n  port: ${DEFAULT_WEB_UI.port}\\n`)
	);
	expect(items('no_proxy', 'list')).toEqual(DEFAULT_NO_PROXY.list);
	expect(items('no_proxy', 'from_env')).toEqual(DEFAULT_NO_PROXY.from_env);
	expect(items('no_proxy', 'from_file')).toEqual(DEFAULT_NO_PROXY.from_file);
});
