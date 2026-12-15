import { changedFields, type Changed } from './changedFields';
import type { IP } from './types';

// The global IP settings as the Settings page edits them: the one family kept, ipv4 setting
// disable_ipv6 and ipv6 disable_ipv4; '' keeps both, as both flags set, which is invalid, would not.
export interface IPDraft {
	family: 'ipv4' | 'ipv6' | '';
}

const familyOf = (ip: IP | null | undefined): IPDraft['family'] =>
	ip?.disable_ipv6 && !ip.disable_ipv4
		? 'ipv4'
		: ip?.disable_ipv4 && !ip.disable_ipv6
			? 'ipv6'
			: '';

export const ipDraftFrom = (ip: IP | null | undefined, defaults: IP = {}): IPDraft => ({
	family: ip?.disable_ipv4 || ip?.disable_ipv6 ? familyOf(ip) : familyOf(defaults)
});

export const ipChanged = (draft: IPDraft, defaults: IP = {}): Changed<IPDraft> =>
	changedFields<IPDraft>(draft, ipDraftFrom(null, defaults));

export function readIP(draft: IPDraft, defaults: IP = {}): IP {
	const ip: IP = {};
	if (!ipChanged(draft, defaults).family) return ip;
	if (draft.family === 'ipv4') ip.disable_ipv6 = true;
	if (draft.family === 'ipv6') ip.disable_ipv4 = true;
	return ip;
}

export const ipSnapshot = (draft: IPDraft): string => JSON.stringify(draft);
