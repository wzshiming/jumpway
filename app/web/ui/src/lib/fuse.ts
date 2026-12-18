import { redactCredentials } from './format';
import { t } from './i18n.svelte';
import type { FuseBlock, Status } from './types';

// Whether JumpWay offers the fuse here: its one behavior, block, needs the packet filter of TPROXY.
export const fuseOffered = (current: Status | null | undefined): boolean =>
	current?.fuse?.block?.supported === true;

// The block of the fuse of the TUN or TPROXY entry that is on, unless its settings leave it off or
// JumpWay does not offer it here.
export function activeFuseBlock(current: Status | null | undefined): FuseBlock | null {
	const block = current?.fuse?.block;
	const modes = current?.modes;
	if (!block?.supported || !modes) return null;
	const on = [modes.tun, modes.tproxy].some(
		(mode) => mode?.supported && mode.rule && mode.fuse?.block
	);
	return on ? block : null;
}

// on, standing by while the entry is up; blocking, while it is not; failed, when it would block and
// cannot, with why.
export type FuseBlockState = 'on' | 'blocking' | 'failed';

export function fuseBlockState(block: FuseBlock): FuseBlockState {
	if (block.blocking) return 'blocking';
	return block.error ? 'failed' : 'on';
}

// What the block does, in a word.
export function fuseBlockLabel(block: FuseBlock): string {
	switch (fuseBlockState(block)) {
		case 'blocking':
			return t('fuseBlocking');
		case 'failed':
			return t('fuseFailed');
		default:
			return t('modeOn');
	}
}

// Why the block cannot block while it would, its proxy credentials masked; '' when it can.
export function fuseBlockError(block: FuseBlock): string {
	return fuseBlockState(block) === 'failed' ? redactCredentials(block.error ?? '') : '';
}
