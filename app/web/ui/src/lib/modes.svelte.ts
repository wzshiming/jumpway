import { configsApi, errorMessage } from './api';
import { busy } from './busy.svelte';
import { redactCredentials } from './format';
import { t, type MessageKey } from './i18n.svelte';
import { list } from './list';
import { status } from './status.svelte';
import { toasts } from './toast.svelte';
import type { Mode, ModeName, Modes, RuleStatus, Status } from './types';

// The proxy modes, in the order of the tray's menu.
export const MODES: readonly {
	name: ModeName;
	key: keyof Modes;
	label: MessageKey;
	help: MessageKey;
}[] = [
	{ name: 'system-proxy', key: 'system_proxy', label: 'systemProxy', help: 'help.systemProxy' },
	{ name: 'tun', key: 'tun', label: 'tun', help: 'help.tun' },
	{ name: 'tproxy', key: 'tproxy', label: 'tproxy', help: 'help.tproxy' }
];

export type ModeEntry = (typeof MODES)[number] & { mode: Mode };

// The modes JumpWay offers here, with their state; none from a JumpWay that does not tell them.
export function offeredModes(current: Status | null | undefined): ModeEntry[] {
	const modes = current?.modes;
	if (!modes) return [];
	return MODES.filter((entry) => modes[entry.key]?.supported).map((entry) => ({
		...entry,
		mode: modes[entry.key]
	}));
}

// off; on, with what it runs on (the system proxy's address, the TUN's interface, the packet
// filter backend); starting, before the capture is up; failed, with why.
export type ModeState = 'off' | 'on' | 'starting' | 'failed';

export interface ModeRun {
	state: ModeState;
	rule: string;
	detail: string;
}

// How a mode runs, from its rule's runtime entry.
export function modeRun(name: ModeName, mode: Mode, rules: readonly RuleStatus[]): ModeRun {
	const rule = mode.rule ?? '';
	if (!rule) return { state: 'off', rule, detail: '' };
	const runtime = rules.find((entry) => entry.name === rule);
	if (name === 'system-proxy') return { state: 'on', rule, detail: runtime?.address ?? '' };
	const on = name === 'tun' ? runtime?.tun : runtime?.tproxy;
	if (on) return { state: 'on', rule, detail: on };
	if (runtime?.error) return { state: 'failed', rule, detail: redactCredentials(runtime.error) };
	return { state: 'starting', rule, detail: '' };
}

// A mode as the tray labels it: Off, its rule, and what a capture runs on once it is up.
export function modeLabel(name: ModeName, mode: Mode, rules: readonly RuleStatus[]): string {
	const run = modeRun(name, mode, rules);
	if (run.state === 'off') return t('modeOff');
	if (run.state === 'on' && name !== 'system-proxy' && run.detail)
		return `${run.rule} (${run.detail})`;
	return run.rule;
}

// The rule each mode is being switched to, while the switch is saved.
let pending = $state<Partial<Record<ModeName, string>>>({});

// Switches the modes as the tray does: the tray and every page then show the change.
export const modeSwitch = {
	// The rule the mode is being switched to, '' for off; undefined when it is not.
	pending(name: ModeName): string | undefined {
		return pending[name];
	},
	// Runs the mode from rule, or turns it off for ''; a failure is told. Turning TUN or TPROXY on
	// turns the other off, which the status then shows.
	async select(name: ModeName, rule: string) {
		if (pending[name] !== undefined) return;
		pending = { ...pending, [name]: rule };
		try {
			await busy.run(() => configsApi.selectMode(name, rule));
		} catch (reason) {
			const label = MODES.find((entry) => entry.name === name)?.label ?? 'tun';
			toasts.error(t('modeSwitchFailed', { mode: t(label), error: errorMessage(reason) }));
		}
		await status.refresh();
		const { [name]: _done, ...rest } = pending;
		pending = rest;
	}
};

// The runtime entries of the rules, for the modes' state.
export const runtimeRules = (current: Status | null | undefined): RuleStatus[] =>
	list(current?.rules);
