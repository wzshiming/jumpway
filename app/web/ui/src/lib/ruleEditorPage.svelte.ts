import { ApiError, configsApi, errorMessage, isAborted } from './api';
import { busy } from './busy.svelte';
import { confirm } from './confirm';
import { t } from './i18n.svelte';
import { router } from './router.svelte';
import { duplicateRoute, HOME_ROUTE, ruleRoute } from './routes';
import { hostPort, virtualAddress, virtualChannels } from './rule';
import {
	draftFrom,
	duplicateName,
	emptyDraft,
	readRule,
	snapshot,
	wayOf,
	type DraftErrors,
	type RuleDraft
} from './ruleEditor';
import { status } from './status.svelte';
import { toasts } from './toast.svelte';
import { list, type Address, type Rule } from './types';

// One request of a kind at a time: starting another aborts the one before, whose outcome is then stale.
export class LatestRequest {
	#controller: AbortController | null = null;

	start() {
		this.#controller?.abort();
		const own = new AbortController();
		this.#controller = own;
		return {
			signal: own.signal,
			// Whether no request has started or been aborted since this one.
			current: () => this.#controller === own,
			// Ends this request, if it is still the latest.
			finish: () => {
				if (this.#controller === own) this.#controller = null;
			}
		};
	}

	abort() {
		this.#controller?.abort();
		this.#controller = null;
	}
}

// Runs a change to the config: resolves true once it is applied, and false once it is saved but not applied, which
// it warns about. Any other failure rejects.
export async function commit(change: () => Promise<unknown>): Promise<boolean> {
	try {
		await busy.run(change);
		return true;
	} catch (reason) {
		if (!(reason instanceof ApiError && reason.saved)) throw reason;
		toasts.warning(errorMessage(reason));
		return false;
	}
}

// How save ended: the draft did not read as a rule (errors says why), the request failed (saveError says why), or the
// rule was saved. skipped: nothing was asked, as a load or another request was running.
export type SaveOutcome = 'skipped' | 'invalid' | 'failed' | 'saved';

// The state of the rule editor page: the draft it edits, what it was loaded from, and the other rules and the web
// UI address it is checked against. The page binds its steps to draft and errors.
export class RuleEditorPage {
	// The name the backend knows the rule by; set once a new rule is first saved so a retry is a PUT.
	savedName = $state<string | null>(null);
	// The rule a new rule starts from a copy of, at #/new?rule=<name>; '' for none.
	readonly source: string;
	// Bound by the form; `ready` gates it until the stored rule has been copied in.
	draft = $state<RuleDraft>(emptyDraft());
	ready = $state(false);
	loading = $state(false);
	saving = $state(false);
	loadError = $state.raw<unknown>(null);
	saveError = $state<string | null>(null);
	errors = $state<DraftErrors>({});
	// All rules, for virtual peer links and channel suggestions; null while unknown.
	peerRules = $state.raw<Rule[] | null>(null);
	// The configured web UI address the server checks listen addresses against; null while unknown.
	webUI = $state.raw<Address | null>(null);

	#baseline = $state('');
	#rule = new LatestRequest();
	#peers = new LatestRequest();
	#webUI = new LatestRequest();

	readonly dirty = $derived(this.ready && snapshot(this.draft) !== this.#baseline);
	readonly forwarding = $derived(this.draft.mode === 'forward');
	readonly listenVirtual = $derived(this.draft.listen.kind === 'virtual');
	readonly targetVirtual = $derived(this.forwarding && this.draft.target.kind === 'virtual');
	readonly title = $derived(this.savedName ?? t('newRule'));
	readonly listenLabel = $derived(
		this.listenVirtual
			? virtualAddress(this.draft.listen.virtual.trim())
			: hostPort(this.draft.listen.host.trim(), this.draft.listen.port.trim() || '0')
	);
	readonly targetLabel = $derived(
		this.targetVirtual
			? virtualAddress(this.draft.target.virtual.trim())
			: this.forwarding && this.draft.target.port.trim()
				? hostPort(this.draft.target.host.trim(), this.draft.target.port.trim())
				: ''
	);
	readonly listenWay = $derived(this.listenVirtual ? [] : wayOf(this.draft.listen.way));
	readonly forwardWay = $derived(this.targetVirtual ? [] : wayOf(this.draft.forward.way));
	readonly self = $derived(this.savedName ?? '');
	readonly listenChannels = $derived(virtualChannels(this.peerRules ?? [], 'listen', this.self));
	readonly targetChannels = $derived(virtualChannels(this.peerRules ?? [], 'forward', this.self));
	readonly notFound = $derived(
		this.loadError instanceof ApiError &&
			this.loadError.status === 400 &&
			/not found/.test(this.loadError.message)
	);

	// null edits a new rule, a copy of source when it names one.
	constructor(name: string | null, source: string) {
		this.savedName = name;
		this.source = name === null ? source : '';
	}

	// Loads the draft and guards leaving it while dirty; returns the cleanup.
	mount(): () => void {
		this.load();
		const unregister = router.registerLeaveGuard(() => this.dirty);
		return () => {
			unregister();
			this.#rule.abort();
			this.#peers.abort();
			this.#webUI.abort();
		};
	}

	// Asks before the window unloads a dirty draft; for an effect, which it returns the cleanup of.
	warnBeforeUnload(): (() => void) | undefined {
		if (!this.dirty) return;
		const warn = (event: BeforeUnloadEvent) => {
			event.preventDefault();
			event.returnValue = '';
		};
		window.addEventListener('beforeunload', warn);
		return () => window.removeEventListener('beforeunload', warn);
	}

	load = () => {
		this.#rule.abort();
		this.loadError = null;
		this.saveError = null;
		this.errors = {};
		const peers = this.#loadPeers();
		this.#loadWebUI();
		const stored = this.savedName ?? (this.source || null);
		if (stored === null) {
			this.#adopt(emptyDraft());
			return;
		}
		const request = this.#rule.start();
		this.loading = true;
		configsApi
			.getRule(stored, request.signal)
			.then(
				async (rule) => {
					// A copy's name suggestion waits for the peer list, which never rejects.
					const taken = this.savedName === null ? await peers : null;
					if (!request.current()) return;
					if (this.savedName === null) this.#adoptCopy(rule, taken);
					else this.#adopt(draftFrom(rule));
				},
				(reason: unknown) => {
					if (request.current() && !isAborted(reason)) this.loadError = reason;
				}
			)
			.finally(() => {
				if (!request.current()) return;
				request.finish();
				this.loading = false;
			});
	};

	// Saves the draft once it reads as a rule, and moves to the rule's route, which a new or renamed rule changes.
	async save(): Promise<SaveOutcome> {
		if (!this.ready || busy.value || this.loading) return 'skipped';
		const result = readRule(this.draft, {
			others: this.peerRules ?? [],
			self: this.savedName,
			webUI: this.webUI
		});
		if (!result.ok) {
			this.errors = result.errors;
			return 'invalid';
		}
		this.errors = {};
		this.saveError = null;
		const rule = result.rule;
		const previous = this.savedName;
		let applied: boolean;
		this.saving = true;
		try {
			// On disk but not applied: the rule exists under its new name, so a retry must not POST again.
			applied = await commit(() =>
				previous === null ? configsApi.createRule(rule) : configsApi.updateRule(previous, rule)
			);
		} catch (reason) {
			this.saveError = errorMessage(reason);
			this.saving = false;
			return 'failed';
		}
		this.saving = false;
		this.#markClean();
		this.savedName = rule.name;
		if (this.peerRules) {
			this.peerRules = [...this.peerRules.filter((entry) => entry.name !== previous), rule];
		}
		if (applied) toasts.success(t('saved'));
		void status.refresh();
		const hash = ruleRoute(rule.name);
		if (router.route.hash !== hash) await router.navigate(hash, { replace: true });
		return 'saved';
	}

	// Deletes the saved rule once confirmed, and goes back to the overview.
	async remove() {
		const current = this.savedName;
		if (!this.ready || current === null || busy.value) return;
		const ok = await confirm({
			message: t('confirmDeleteRule', { name: current }),
			confirmLabel: t('deleteRule'),
			danger: true
		});
		if (!ok) return;
		this.saveError = null;
		let applied: boolean;
		try {
			applied = await commit(() => configsApi.deleteRule(current));
		} catch (reason) {
			this.saveError = errorMessage(reason);
			return;
		}
		this.#markClean();
		if (applied) toasts.success(t('deleted'));
		void status.refresh();
		await router.navigate(HOME_ROUTE, { replace: true });
	}

	// Through the router so a dirty draft is asked about first.
	duplicate = () => {
		if (this.savedName !== null) void router.navigate(duplicateRoute(this.savedName));
	};

	#adopt(next: RuleDraft) {
		this.draft = next;
		this.#baseline = snapshot(next);
		this.ready = true;
	}

	// A copy is dirty from the start: leaving asks, and Save creates it under the suggested name.
	#adoptCopy(rule: Rule, taken: readonly Rule[] | null) {
		const next = draftFrom(rule);
		next.name = duplicateName(
			rule.name,
			(taken ?? []).map((entry) => entry.name)
		);
		this.draft = next;
		this.#baseline = snapshot(emptyDraft());
		this.ready = true;
	}

	#markClean() {
		this.#baseline = snapshot(this.draft);
	}

	// Resolves to the rule list, or null once its failure has been reported.
	#loadPeers(): Promise<Rule[] | null> {
		const request = this.#peers.start();
		return configsApi.listRules(request.signal).then(
			(value) => {
				if (!request.current()) return null;
				this.peerRules = list(value);
				return this.peerRules;
			},
			(reason: unknown) => {
				if (request.current() && !isAborted(reason)) toasts.error(errorMessage(reason));
				return null;
			}
		);
	}

	// Only refines a check the server repeats, so a failed load stays quiet and skips it.
	#loadWebUI() {
		const request = this.#webUI.start();
		configsApi.getWebUI(request.signal).then(
			(address) => {
				if (request.current()) this.webUI = address;
			},
			() => {
				if (request.current()) this.webUI = null;
			}
		);
	}
}
