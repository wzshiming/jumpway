import type { MessageKey } from './i18n.svelte';
import { SETTINGS_SECTIONS, type SettingsSection } from './routes';

// The names of the settings sections in the sidebar and the page title.
export const SECTION_LABELS: Record<SettingsSection, MessageKey> = {
	'web-ui': 'settingsSection.webUI',
	ip: 'settingsSection.ip',
	'no-proxy': 'settingsSection.noProxy',
	udp: 'settingsSection.udp',
	dns: 'settingsSection.dns',
	tun: 'settingsSection.tun',
	tproxy: 'settingsSection.tproxy',
	compatibility: 'settingsSection.compatibility',
	'ip-location': 'settingsSection.ipLocation',
	authorization: 'settingsSection.authorization'
};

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
	has(section: SettingsSection): boolean {
		return dirty[section];
	},
	report(next: Record<SettingsSection, boolean>) {
		dirty = next;
	},
	clear() {
		dirty = cleanSections();
	}
};
