import { expect, test } from 'vitest';
import { en } from './en';
import { zh } from './zh';

type AreaModule = Record<string, Record<string, string>>;

// Spreading the areas into one dictionary would let a later area silently override a shared key.
const languages = [
	{ merged: en, areas: import.meta.glob<AreaModule>('./en/*.ts', { eager: true }) },
	{ merged: zh, areas: import.meta.glob<AreaModule>('./zh/*.ts', { eager: true }) }
];

test('the area files of each language share no keys and together make its dictionary', () => {
	for (const { merged, areas } of languages) {
		const seen = new Map<string, string>();
		const shared: string[] = [];
		for (const [file, exports] of Object.entries(areas)) {
			for (const messages of Object.values(exports)) {
				for (const key of Object.keys(messages)) {
					if (seen.has(key)) shared.push(`${key} in ${seen.get(key)} and ${file}`);
					seen.set(key, file);
				}
			}
		}
		expect(Object.keys(areas).length).toBeGreaterThan(1);
		expect(shared).toEqual([]);
		expect([...seen.keys()].sort()).toEqual(Object.keys(merged).sort());
	}
});
