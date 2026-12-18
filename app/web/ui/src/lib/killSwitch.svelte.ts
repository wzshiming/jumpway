import { configsApi, errorMessage } from './api';
import { busy } from './busy.svelte';
import { redactCredentials } from './format';
import { t } from './i18n.svelte';
import { status } from './status.svelte';
import { toasts } from './toast.svelte';
import type { KillSwitch, Status } from './types';

// The kill switch, unless JumpWay does not offer it here or does not tell it.
export function offeredKillSwitch(current: Status | null | undefined): KillSwitch | null {
	const kill = current?.kill_switch;
	return kill?.supported ? kill : null;
}

// off; on, standing by while the TUN or TPROXY entry is up or off; blocking, while the entry is on
// but not up; failed, when it would block and cannot, with why.
export type KillSwitchState = 'off' | 'on' | 'blocking' | 'failed';

export function killSwitchState(kill: KillSwitch): KillSwitchState {
	if (!kill.enabled) return 'off';
	if (kill.blocking) return 'blocking';
	return kill.error ? 'failed' : 'on';
}

// What the kill switch does, in a word.
export function killSwitchLabel(kill: KillSwitch): string {
	switch (killSwitchState(kill)) {
		case 'off':
			return t('modeOff');
		case 'blocking':
			return t('killSwitchBlocking');
		case 'failed':
			return t('killSwitchFailed');
		default:
			return t('modeOn');
	}
}

// Why the kill switch cannot block while it would, its proxy credentials masked; '' when it can.
export function killSwitchError(kill: KillSwitch): string {
	return killSwitchState(kill) === 'failed' ? redactCredentials(kill.error ?? '') : '';
}

// The setting the kill switch is being switched to, while the switch is saved.
let pending = $state<boolean | undefined>(undefined);

// Switches the kill switch as the tray does: the tray and every page then show the change.
export const killSwitch = {
	// The setting it is being switched to; undefined when it is not.
	get pending(): boolean | undefined {
		return pending;
	},
	// Turns it on or off; a failure is told.
	async set(enabled: boolean) {
		if (pending !== undefined) return;
		pending = enabled;
		try {
			await busy.run(() => configsApi.setKillSwitch(enabled));
		} catch (reason) {
			toasts.error(t('killSwitchSwitchFailed', { error: errorMessage(reason) }));
		}
		await status.refresh();
		pending = undefined;
	}
};
