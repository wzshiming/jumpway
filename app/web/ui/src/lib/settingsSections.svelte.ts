import { t, type MessageKey } from './i18n.svelte';
import { pageOfSection, SETTINGS_SECTIONS, type FormSection, type SettingsSection } from './routes';

// The names of the settings sections, and of the lists, in the sidebar and the page title.
export const SECTION_LABELS: Record<FormSection, MessageKey> = {
	'web-ui': 'settingsSection.webUI',
	language: 'settingsSection.language',
	startup: 'settingsSection.startup',
	ip: 'settingsSection.ip',
	'no-proxy': 'settingsSection.noProxy',
	'system-proxy': 'settingsSection.systemProxy',
	nodes: 'page.nodes',
	lists: 'settingsSection.lists',
	udp: 'settingsSection.udp',
	dns: 'settingsSection.dns',
	'fake-ip': 'settingsSection.fakeIP',
	'transparent-proxy': 'settingsSection.transparentProxy',
	tun: 'settingsSection.tun',
	tproxy: 'settingsSection.tproxy',
	compatibility: 'settingsSection.compatibility',
	'ip-location': 'settingsSection.ipLocation',
	defaults: 'settingsSection.defaults',
	authorization: 'settingsSection.authorization'
};

// What a section is for: behind the page header's question mark, and its form's description. The
// IP location and the lists ones name where their downloads are stored, once the page knows.
export function sectionHelp(section: FormSection, cacheDir = ''): string | null {
	switch (section) {
		case 'web-ui':
			return null;
		case 'language':
			return t('languageIntro');
		case 'startup':
			return t('startupIntro');
		case 'ip':
			return t('ipIntro');
		case 'no-proxy':
			return t('noProxyIntro');
		case 'system-proxy':
			return t('systemProxy.intro');
		case 'nodes':
			return t('nodes.intro');
		case 'lists':
			return t('lists.intro') + (cacheDir ? ' ' + t('lists.cacheDir', { dir: cacheDir }) : '');
		case 'udp':
			return t('udpScope');
		case 'dns':
			return t('dnsScope');
		case 'fake-ip':
			return t('fakeIPScope');
		case 'transparent-proxy':
			return t('captureIntro') + ' ' + t('transparentScope');
		case 'tun':
			return t('captureIntro') + ' ' + t('tunScope');
		case 'tproxy':
			return t('captureIntro') + ' ' + t('tproxyScope');
		case 'compatibility':
			return t('compatibilityIntro');
		case 'ip-location':
			return (
				t('ipLocationHint') + (cacheDir ? ' ' + t('ipLocationCacheDir', { dir: cacheDir }) : '')
			);
		case 'defaults':
			return t('defaultsIntro');
		case 'authorization':
			return t('authorizationIntro');
	}
}

// Every section, none holding unsaved edits.
export const cleanSections = (): Record<SettingsSection, boolean> =>
	Object.fromEntries(SETTINGS_SECTIONS.map((section) => [section, false])) as Record<
		SettingsSection,
		boolean
	>;

let dirty = $state(cleanSections());

// Which sections hold unsaved edits, for the sidebar's dots; the settings page reports them while
// it is open and clears them when it closes.
export const settingsDirty = {
	// A page is dirty while any of its sections is, as the TUN and TPROXY sections of the page of the
	// transparent proxy.
	has(section: SettingsSection): boolean {
		return SETTINGS_SECTIONS.some((key) => pageOfSection(key) === section && dirty[key]);
	},
	report(next: Record<SettingsSection, boolean>) {
		dirty = next;
	},
	clear() {
		dirty = cleanSections();
	}
};
