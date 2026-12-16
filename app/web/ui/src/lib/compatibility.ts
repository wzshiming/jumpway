import type { MessageKey } from './i18n.svelte';
import type { CompatibilityOption } from './types';

// Whether each option is on, by name: the draft of the Compatibility section.
export type CompatibilitySwitches = Record<string, boolean>;

// The name and the explanation of the options this UI knows; another one shows its name and what it adds.
const KNOWN: Record<string, { label: MessageKey; help: MessageKey }> = {
	tailscale: { label: 'compatibility.tailscale', help: 'compatibility.tailscale.help' }
};

export const optionMessages = (name: string) => KNOWN[name] ?? null;

export const compatibilitySwitches = (
	compatibility: readonly CompatibilityOption[]
): CompatibilitySwitches =>
	Object.fromEntries(compatibility.map((option) => [option.name, option.enabled]));

// The switches the draft changes from the saved ones, which are all the PUT names: the server
// keeps the others as they are.
export function changedSwitches(
	saved: CompatibilitySwitches,
	draft: CompatibilitySwitches
): CompatibilitySwitches {
	return Object.fromEntries(Object.entries(draft).filter(([name, on]) => saved[name] !== on));
}

// The sets an option adds, as name = networks, for its description.
export const optionSets = (option: CompatibilityOption): string =>
	Object.entries(option.sets ?? {})
		.sort(([a], [b]) => a.localeCompare(b))
		.map(([name, networks]) => `@${name} = ${networks.join(', ')}`)
		.join('; ');
