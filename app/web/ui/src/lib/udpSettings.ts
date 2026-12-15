import { changedFields, type Changed } from './changedFields';
import type { MessageKey } from './i18n/en';
import { idleText, parseIdle } from './ruleEditor';
import type { UDP } from './types';

// The global UDP settings as the Settings page edits them, unset fields filled with their defaults;
// mode and nat have no default value but their own '' choice.
export interface UDPDraft {
	mode: NonNullable<UDP['mode']> | '';
	nat: NonNullable<UDP['nat']> | '';
	idle: string;
}

export interface UDPErrors {
	udpIdle?: MessageKey;
}

export type UDPReadResult = { ok: true; udp: UDP } | { ok: false; errors: UDPErrors };

export const udpDraftFrom = (udp: UDP | null | undefined, defaults: UDP = {}): UDPDraft => ({
	mode: udp?.mode ?? defaults.mode ?? '',
	nat: udp?.nat ?? defaults.nat ?? '',
	idle: idleText(udp?.idle || defaults.idle)
});

// An empty or 0 idle stands for the default; an invalid one is kept as typed.
const normal = (draft: UDPDraft, defaults: UDP) => {
	const idle = parseIdle(draft.idle);
	return {
		mode: draft.mode,
		nat: draft.nat,
		idle: idle === null ? draft.idle.trim() : idle || (defaults.idle ?? 0)
	};
};

export const udpChanged = (draft: UDPDraft, defaults: UDP = {}): Changed<UDPDraft> =>
	changedFields<UDPDraft>(normal(draft, defaults), normal(udpDraftFrom(null, defaults), defaults));

export function readUDP(draft: UDPDraft, defaults: UDP = {}): UDPReadResult {
	const idle = parseIdle(draft.idle);
	if (idle === null) return { ok: false, errors: { udpIdle: 'idleInvalid' } };
	const changed = udpChanged(draft, defaults);
	const udp: UDP = {};
	if (changed.mode && draft.mode) udp.mode = draft.mode;
	if (changed.nat && draft.nat) udp.nat = draft.nat;
	if (changed.idle && idle) udp.idle = idle;
	return { ok: true, udp };
}

export const udpSnapshot = (draft: UDPDraft, defaults: UDP = {}): string =>
	JSON.stringify(normal(draft, defaults));
