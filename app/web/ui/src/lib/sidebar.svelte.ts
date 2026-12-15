import { readStorage, writeStorage } from './storage';

const SIDEBAR_STORAGE_KEY = 'jumpway.sidebarCollapsed';
export const SIDEBAR_ID = 'sidebar';

let collapsed = $state(false);

// The desktop sidebar's width: the labelled column or an icon rail. The drawer never collapses.
export const sidebar = {
	get collapsed() {
		return collapsed;
	},
	set(next: boolean) {
		collapsed = next;
		writeStorage(SIDEBAR_STORAGE_KEY, String(next));
	},
	toggle() {
		sidebar.set(!collapsed);
	},
	init() {
		collapsed = readStorage(SIDEBAR_STORAGE_KEY) === 'true';
	}
};
