import { configsApi } from './api';
import { list } from './list';
import { createLoader, type Loader } from './loader.svelte';
import type { Rule } from './types';

const read = (): Loader<Rule[]> =>
	createLoader((signal) => configsApi.listRules(signal).then((answer) => list(answer)));

let loader = $state.raw(read());

// The configured rules as the detail cards read them. The cards share one read, which a card
// starts when it opens unless one is out. Closing a card does not abort it: a click on a rule
// link opens the rule's card and leaves the page at once, and the next card can use the answer.
export const configuredRules = {
	// The last rules read, kept while a newer read is out or after one fails; null before any.
	get rules(): readonly Rule[] | null {
		return loader.value ?? null;
	},
	get error(): unknown {
		return loader.error;
	},
	refresh() {
		if (!loader.loading) loader.load();
	},
	// Forgets the rules read, for tests.
	reset() {
		loader.abort();
		loader = read();
	}
};
