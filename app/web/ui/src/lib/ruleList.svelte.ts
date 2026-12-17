import { configsApi } from './api';
import { createLoader, type Loader } from './loader.svelte';
import { list } from './list';
import type { Rule } from './types';

type ListRules = (signal: AbortSignal) => Promise<Rule[] | null>;

// The configured rules as a page reads them: one read at a time, a newer read supersedes an older
// one, and an aborted read changes nothing.
export class RuleList {
	// The page's copy: each read replaces it, and the page may replace it after a write.
	rules = $state.raw<Rule[] | null>(null);
	readonly #loader: Loader<Rule[] | null>;

	constructor(listRules: ListRules = (signal) => configsApi.listRules(signal)) {
		this.#loader = createLoader(listRules, (value) => {
			this.rules = list(value);
		});
	}

	get error(): unknown {
		return this.#loader.error;
	}

	get loading(): boolean {
		return this.#loader.loading;
	}

	// Whether a read is still open: its answer may predate a write made meanwhile.
	get reading(): boolean {
		return this.#loader.loading;
	}

	load = () => {
		this.#loader.load();
	};

	// Leaving the page: an open read is dropped and its answer ignored.
	abort() {
		this.#loader.abort();
	}
}
