import { ApiError, configsApi, errorMessage, isAborted } from './api';
import { busy } from './busy.svelte';
import { confirm, type ConfirmOptions } from './confirm';
import { t } from './i18n.svelte';
import { toasts } from './toast.svelte';
import type { Rule } from './types';
import { runWrite } from './write';

// How a write ended: applied, written but not reloaded (`saved`), unknown (`unreachable`), or refused.
export type WriteOutcome = 'applied' | 'saved' | 'unreachable' | 'failed';

export interface RuleActionDeps {
	api: Pick<typeof configsApi, 'getRule' | 'updateRule' | 'deleteRule'>;
	busy: <T>(task: () => Promise<T>) => Promise<T>;
	toasts: Pick<typeof toasts, 'success' | 'warning' | 'error'>;
	confirm: (options: ConfirmOptions) => Promise<boolean>;
}

const DEFAULT_DEPS: RuleActionDeps = {
	api: configsApi,
	busy: (task) => busy.run(task),
	toasts,
	confirm
};

// What the page that lists the rules does once an action lands.
export interface RuleActionsHost {
	// Aborted when the page is left: a re-read still in flight then never becomes a write.
	signal: AbortSignal;
	// Names with a write or a delete question in flight; only their own switch and Delete wait.
	pending: Set<string>;
	// What the backend now stores replaces the page's copy.
	adopt(stored: Rule): void;
	// The rule is gone from the backend: drops it from the page's list and reads the list again.
	forget(name: string): void;
	// Reads the list again.
	reload(): void;
}

// Runs a write and toasts a failure; a `saved` or `unreachable` failure is a warning, any other an error.
export async function attemptWrite(
	write: () => Promise<unknown>,
	deps: Pick<RuleActionDeps, 'busy' | 'toasts'> = DEFAULT_DEPS
): Promise<WriteOutcome> {
	const result = await runWrite(() => deps.busy(write));
	if (result.kind === 'applied') return 'applied';
	if (result.kind === 'saved') {
		deps.toasts.warning(errorMessage(result.reason));
		return 'saved';
	}
	if (result.reason instanceof ApiError && result.reason.unreachable) {
		deps.toasts.warning(t('saveUncertain'));
		return 'unreachable';
	}
	deps.toasts.error(errorMessage(result.reason));
	return 'failed';
}

// The stored rule with only its switch changed: enabled drops `disabled` rather than writing false.
export function withEnabled(latest: Rule, enabled: boolean): Rule {
	const { disabled: _, ...rest } = latest;
	return enabled ? rest : { ...rest, disabled: true };
}

// Each name runs one action at a time; a second one while the first is open is ignored.
async function exclusive(host: RuleActionsHost, name: string, action: () => Promise<void>) {
	if (host.pending.has(name)) return;
	host.pending.add(name);
	try {
		await action();
	} finally {
		host.pending.delete(name);
	}
}

export function ruleActions(host: RuleActionsHost, deps: RuleActionDeps = DEFAULT_DEPS) {
	const { signal } = host;

	function setEnabled(name: string, enabled: boolean): Promise<void> {
		return exclusive(host, name, async () => {
			// Re-read first so fields hidden from this page are written back as they are now.
			let latest: Rule;
			try {
				latest = await deps.api.getRule(name, signal);
			} catch (reason) {
				if (!signal.aborted && !isAborted(reason)) deps.toasts.error(errorMessage(reason));
				return;
			}
			// A read that outlived the abort still answers after the page is left: too late to write.
			if (signal.aborted) return;
			const next = withEnabled(latest, enabled);
			const outcome = await attemptWrite(() => deps.api.updateRule(name, next), deps);
			if (outcome === 'failed') return;
			if (outcome === 'unreachable') {
				// The answer was lost: the stored rule, if it can be read, is the only truth.
				if (signal.aborted) return;
				try {
					host.adopt(await deps.api.getRule(name, signal));
				} catch {
					// Still unreachable; the switch keeps showing the last known state.
				}
				return;
			}
			host.adopt(next);
			if (outcome === 'applied') deps.toasts.success(t('saved'));
		});
	}

	function remove(name: string): Promise<void> {
		return exclusive(host, name, async () => {
			const ok = await deps.confirm({
				message: t('confirmDeleteRule', { name }),
				confirmLabel: t('deleteRule'),
				danger: true
			});
			// The page may have been left while the question was open: then nothing is deleted.
			if (!ok || signal.aborted) return;
			const outcome = await attemptWrite(() => deps.api.deleteRule(name), deps);
			if (outcome === 'failed') return;
			if (outcome === 'unreachable') {
				if (!signal.aborted) host.reload();
				return;
			}
			if (outcome === 'applied') deps.toasts.success(t('deleted'));
			if (!signal.aborted) host.forget(name);
		});
	}

	return { setEnabled, remove };
}
