import { defaultOption, t } from './i18n.svelte';

// How a download that can choose a rule of its own goes, the IP location databases, a URL of a list or a hosts file
// of a DNS, as its "Download through" select gives it: DOWNLOAD_DEFAULT follows the download rule of the defaults,
// DOWNLOAD_DIRECT downloads directly whatever that rule, and any other value is the name of the rule it downloads
// through. A rule's name cannot hold "/", so DOWNLOAD_DIRECT is never one.
export const DOWNLOAD_DEFAULT = '';
export const DOWNLOAD_DIRECT = '/direct';

// The fields a download chooses its way by, as the config holds them.
export interface DownloadFields {
	download_rule?: string;
	download_direct?: boolean;
}

// The choice of a download as the config holds it: its own rule first, as the server takes it.
export const downloadChoice = (stored: DownloadFields): string =>
	stored.download_rule || (stored.download_direct ? DOWNLOAD_DIRECT : DOWNLOAD_DEFAULT);

// A choice as the server takes it: nothing for the default.
export function downloadFields(choice: string): DownloadFields {
	if (choice === DOWNLOAD_DIRECT) return { download_direct: true };
	return choice ? { download_rule: choice } : {};
}

// The rules a download can choose: the proxy rules, and first the rule chosen if it is none of them now, so that it
// is not silently replaced.
export const downloadRuleChoices = (proxyRules: readonly string[], choice: string): string[] =>
	choice && choice !== DOWNLOAD_DIRECT && !proxyRules.includes(choice)
		? [choice, ...proxyRules]
		: [...proxyRules];

// The label of a way to download: through the rule named, or directly for ''.
export const downloadLabel = (rule: string): string =>
	rule ? t('downloadThroughRule', { rule }) : t('downloadDirectly');

// What the default choice of a download does, by the download rule of the defaults; '' downloads directly.
export const downloadDefaultLabel = (rule: string): string => defaultOption(downloadLabel(rule));
