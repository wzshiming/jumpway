import { configsApi, isAborted } from './api';
import { list, type Rule } from './types';

type ListRules = (signal: AbortSignal) => Promise<Rule[] | null>;

// The configured rules as a page reads them: one read at a time, a newer read supersedes an older
// one, and an aborted read changes nothing.
export class RuleList {
	rules = $state.raw<Rule[] | null>(null);
	error = $state.raw<unknown>(null);
	loading = $state(false);
	#controller: AbortController | null = null;
	readonly #listRules: ListRules;

	constructor(listRules: ListRules = (signal) => configsApi.listRules(signal)) {
		this.#listRules = listRules;
	}

	// Whether a read is still open: its answer may predate a write made meanwhile.
	get reading(): boolean {
		return this.#controller !== null;
	}

	load = () => {
		this.#controller?.abort();
		const own = new AbortController();
		this.#controller = own;
		this.loading = true;
		this.error = null;
		this.#listRules(own.signal)
			.then(
				(value) => {
					if (this.#controller === own) this.rules = list(value);
				},
				(reason: unknown) => {
					if (this.#controller === own && !isAborted(reason)) this.error = reason;
				}
			)
			.finally(() => {
				if (this.#controller !== own) return;
				this.#controller = null;
				this.loading = false;
			});
	};

	// Leaving the page: an open read is dropped and its answer ignored.
	abort() {
		this.#controller?.abort();
		this.#controller = null;
		this.loading = false;
	}
}
