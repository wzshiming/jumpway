import { ApiError, configsApi } from './api';
import { t } from './i18n.svelte';
import { createPoller } from './polling.svelte';
import type { Rule, RuleStatus, Status } from './types';

// Often enough for what the tray changes, the modes and the language, to show here soon.
export const STATUS_INTERVAL_MS = 5_000;
const STATUS_MAX_INTERVAL_MS = 60_000;

export const status = createPoller<Status>({
	load: (signal) => configsApi.status(signal),
	intervalMs: STATUS_INTERVAL_MS,
	maxIntervalMs: STATUS_MAX_INTERVAL_MS,
	refreshOnFocus: true
});

type RuntimeState = 'running' | 'stopped' | 'unknown';
type RuleState = 'running' | 'retrying' | 'stopped';
export type RuleCardState = RuleState | 'unknown' | 'disabled';

// Unreachable overrides a stale snapshot: the dot goes back to unknown, as before.
export function runtimeState(): RuntimeState {
	if (status.error instanceof ApiError && status.error.unreachable) return 'unknown';
	const running = status.data?.running;
	return running === true ? 'running' : running === false ? 'stopped' : 'unknown';
}

export const ruleState = (rule: RuleStatus): RuleState =>
	rule.running ? 'running' : (rule.attempt ?? 0) > 0 ? 'retrying' : 'stopped';

// The configuration wins over a stale runtime entry: a disabled rule is disabled, whatever it says.
export function cardState(rule: Pick<Rule, 'disabled'>, runtime: RuleStatus | null): RuleCardState {
	if (rule.disabled) return 'disabled';
	if (!runtime) return 'unknown';
	return ruleState(runtime);
}

// A rule's status chip: its card state and the label shown for it.
export function ruleChip(
	rule: Pick<Rule, 'disabled'>,
	runtime: RuleStatus | null
): { state: RuleCardState; label: string } {
	const state = cardState(rule, runtime);
	if (state === 'disabled') return { state, label: t('disabled') };
	if (state === 'unknown') return { state, label: t('checking') };
	return { state, label: t(state, { attempt: runtime?.attempt ?? 0 }) };
}

interface RuleStateCounts {
	total: number;
	running: number;
	retrying: number;
	stopped: number;
	unknown: number;
	disabled: number;
}

// Runtime entries of rules that are not configured (e.g. just deleted) are not counted.
export function countRuleStates(
	rules: readonly Rule[] | null,
	runtime: readonly RuleStatus[] | null | undefined
): RuleStateCounts {
	const counts: RuleStateCounts = {
		total: 0,
		running: 0,
		retrying: 0,
		stopped: 0,
		unknown: 0,
		disabled: 0
	};
	const entries = runtime ?? [];
	const states = rules
		? rules.map((rule) =>
				cardState(rule, entries.find((entry) => entry.name === rule.name) ?? null)
			)
		: entries.map(ruleState);
	for (const state of states) counts[state]++;
	counts.total = states.length;
	return counts;
}
