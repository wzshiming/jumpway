import { redactCredentials } from './format';
import { t } from './i18n.svelte';
import type { Fuse, Status } from './types';

// Whether JumpWay offers the fuse here: it blocks with the packet filter of TPROXY.
export const fuseOffered = (current: Status | null | undefined): boolean =>
	current?.fuse?.supported === true;

// The fuse of the TUN or TPROXY entry that is on, unless its settings leave it off or
// JumpWay does not offer it here.
export function activeFuse(current: Status | null | undefined): Fuse | null {
	const state = current?.fuse;
	const modes = current?.modes;
	if (!state?.supported || !modes) return null;
	const on = [modes.tun, modes.tproxy].some((mode) => mode?.supported && mode.rule && mode.fuse);
	return on ? state : null;
}

// on, standing by while the entry is up; blocking, while it is not; failed, when it would block and
// cannot, with why.
export type FuseState = 'on' | 'blocking' | 'failed';

export function fuseState(state: Fuse): FuseState {
	if (state.blocking) return 'blocking';
	return state.error ? 'failed' : 'on';
}

// What the fuse does, in a word.
export function fuseLabel(state: Fuse): string {
	switch (fuseState(state)) {
		case 'blocking':
			return t('fuseBlocking');
		case 'failed':
			return t('fuseFailed');
		default:
			return t('modeOn');
	}
}

// Why the fuse cannot block while it would, its proxy credentials masked; '' when it can.
export function fuseError(state: Fuse): string {
	return fuseState(state) === 'failed' ? redactCredentials(state.error ?? '') : '';
}
