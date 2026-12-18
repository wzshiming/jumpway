import { ApiError, configsApi, errorMessage, isAborted } from './api';
import { busy } from './busy.svelte';
import { confirm } from './confirm';
import { t } from './i18n.svelte';
import { list } from './list';
import { LatestRequest } from './loader.svelte';
import { router } from './router.svelte';
import { outlineDrafts } from './ruleRoutes';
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
import type { Address, DNS, Routing, Rule } from './types';
import { writeConfig, writeFailure, type WriteFailure } from './write';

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
	saveError = $state<WriteFailure | null>(null);
	errors = $state<DraftErrors>({});
	// All rules, for virtual peer links and channel suggestions; null while unknown.
	peerRules = $state.raw<Rule[] | null>(null);
	// The configured web UI address the server checks listen addresses against; null while unknown.
	webUI = $state.raw<Address | null>(null);
	// What the routes can be made of, as the server has it; null while unknown, and when it did not
	// say: the editor then offers what it knows itself.
	routing = $state.raw<Routing | null>(null);
	// The names of the lists of the configuration, for the routes to match by; null while unknown.
	lists = $state.raw<string[] | null>(null);
	// The names of the DNS the rule can resolve its domains by; null while unknown.
	dnsChoices = $state.raw<string[] | null>(null);

	#baseline = $state('');
	#rule = new LatestRequest();
	#peers = new LatestRequest();
	#webUI = new LatestRequest();
	#routing = new LatestRequest();
	#dns = new LatestRequest();
	// Aborted when the page is left: a delete confirmed after that is not made.
	#scope = new AbortController();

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
	// The routes that fork the forward way of a proxy rule, as they read: the tree the preview of the
	// route draws.
	readonly forkOutline = $derived(this.forwarding ? [] : outlineDrafts(this.draft.forward.routes));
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

	// Loads the draft; returns the cleanup, which aborts its requests.
	mount(): () => void {
		this.load();
		return () => {
			this.#scope.abort();
			this.#rule.abort();
			this.#peers.abort();
			this.#webUI.abort();
			this.#routing.abort();
			this.#dns.abort();
		};
	}

	load = () => {
		this.#rule.abort();
		this.loadError = null;
		this.saveError = null;
		this.errors = {};
		const peers = this.#loadPeers();
		this.#loadWebUI();
		this.#loadRouting();
		this.#loadDNS();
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
		const read = readRule(this.draft, {
			others: this.peerRules ?? [],
			self: this.savedName,
			webUI: this.webUI
		});
		if (!read.ok) {
			this.errors = read.errors;
			return 'invalid';
		}
		this.errors = {};
		this.saveError = null;
		const rule = read.rule;
		const previous = this.savedName;
		this.saving = true;
		const written = await writeConfig(() =>
			previous === null ? configsApi.createRule(rule) : configsApi.updateRule(previous, rule)
		);
		this.saving = false;
		if (written.kind === 'failed') {
			this.saveError = writeFailure(written.reason);
			return 'failed';
		}
		// On disk, applied or not: the rule exists under its new name, so a retry must not POST again.
		const applied = written.kind === 'applied';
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
		// Back or Forward can leave the page while the question is open.
		if (!ok || this.#scope.signal.aborted || busy.value) return;
		this.saveError = null;
		const result = await writeConfig(() => configsApi.deleteRule(current));
		if (result.kind === 'failed') {
			this.saveError = writeFailure(result.reason);
			return;
		}
		this.#markClean();
		if (result.kind === 'applied') toasts.success(t('deleted'));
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

	// What the routes are offered from. A failed load stays quiet: the editor falls back on the kinds
	// it knows, and a list it does not offer can still be named in the YAML.
	#loadRouting() {
		const request = this.#routing.start();
		const quiet = <T>(value: Promise<T>): Promise<T | null> => value.catch(() => null);
		void Promise.all([
			quiet(configsApi.getRouting(request.signal)),
			quiet(configsApi.getLists(request.signal))
		]).then(([routing, lists]) => {
			if (!request.current()) return;
			this.routing = routing;
			this.lists = lists ? Object.keys(lists) : null;
		});
	}

	// Only offers the DNS to choose from: a failed load stays quiet, and the select keeps the rule's own DNS.
	#loadDNS() {
		const request = this.#dns.start();
		configsApi.getDNS(request.signal).then(
			(dns) => {
				if (request.current()) this.dnsChoices = dnsChoices(dns);
			},
			() => {
				if (request.current()) this.dnsChoices = null;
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

// The DNS a rule can resolve by: those of servers, as one without asks the server a captured query was sent to.
export const dnsChoices = (dns: DNS): string[] =>
	list(dns.groups)
		.filter((group) => list(group.servers).length)
		.map((group) => group.name);
