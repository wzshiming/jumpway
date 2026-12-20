import type { Component } from 'svelte';
import type { SvelteHTMLElements } from 'svelte/elements';
import IconCable from '~icons/lucide/cable';
import IconChartColumn from '~icons/lucide/chart-column';
import IconFileCode from '~icons/lucide/file-code';
import IconGauge from '~icons/lucide/gauge';
import IconLayoutDashboard from '~icons/lucide/layout-dashboard';
import IconMonitorCog from '~icons/lucide/monitor-cog';
import IconMonitorUp from '~icons/lucide/monitor-up';
import IconServer from '~icons/lucide/server';
import IconShieldCheck from '~icons/lucide/shield-check';
import IconAppWindow from '~icons/lucide/app-window';
import IconArrowDownUp from '~icons/lucide/arrow-down-up';
import IconEthernetPort from '~icons/lucide/ethernet-port';
import IconRadar from '~icons/lucide/radar';
import IconLanguages from '~icons/lucide/languages';
import IconListFilter from '~icons/lucide/list-filter';
import IconMapPin from '~icons/lucide/map-pin';
import IconNetwork from '~icons/lucide/network';
import IconPower from '~icons/lucide/power';
import IconPuzzle from '~icons/lucide/puzzle';
import IconRadio from '~icons/lucide/radio';
import IconRouteOff from '~icons/lucide/route-off';
import IconServerCog from '~icons/lucide/server-cog';
import IconSignpost from '~icons/lucide/signpost';
import IconSlidersHorizontal from '~icons/lucide/sliders-horizontal';
import IconSplit from '~icons/lucide/split';
import IconTarget from '~icons/lucide/target';
import IconVenetianMask from '~icons/lucide/venetian-mask';
import IconWaypoints from '~icons/lucide/waypoints';
import { t, type MessageKey } from './i18n.svelte';
import {
	BANDWIDTH_ROUTE,
	EXITS_ROUTE,
	LATENCY_ROUTE,
	LISTS_ROUTE,
	NODES_ROUTE,
	settingsRoute,
	type PageKind,
	type Route,
	type SettingsSection,
	SETTINGS_PAGES,
	pageOfSection
} from './routes';
import { SECTION_LABELS } from './settingsSections.svelte';

export interface NavItem {
	hash: string;
	label: MessageKey;
	// The routes this entry is current for; every PageKind belongs to exactly one entry, settings
	// to one per section.
	kinds: readonly PageKind[];
	icon: Component<SvelteHTMLElements['svg']>;
	// The sidebar heading the entry is listed under; null for the rules entry at the top.
	group: NavGroup;
	// A settings section: the entry is current for its own section of the settings route only.
	section?: SettingsSection;
}

export type NavGroup = null | 'observe' | 'diagnose' | 'configure';

const SECTION_ICONS: Record<SettingsSection, NavItem['icon']> = {
	'web-ui': IconAppWindow,
	language: IconLanguages,
	startup: IconPower,
	ip: IconNetwork,
	'no-proxy': IconRouteOff,
	'system-proxy': IconMonitorUp,
	udp: IconRadio,
	dns: IconSignpost,
	'fake-ip': IconVenetianMask,
	'transparent-proxy': IconWaypoints,
	tun: IconEthernetPort,
	tproxy: IconSplit,
	compatibility: IconPuzzle,
	'ip-location': IconMapPin,
	defaults: IconSlidersHorizontal,
	authorization: IconShieldCheck
};

export const NAV_ITEMS: readonly NavItem[] = [
	{
		hash: '#/',
		label: 'page.overview',
		kinds: ['overview', 'new', 'rule'],
		icon: IconLayoutDashboard,
		group: null
	},
	// Under the rules, whose hops name the nodes and whose routes match by the lists.
	{ hash: NODES_ROUTE, label: 'page.nodes', kinds: ['nodes'], icon: IconServerCog, group: null },
	{ hash: LISTS_ROUTE, label: 'page.lists', kinds: ['lists'], icon: IconListFilter, group: null },
	{
		hash: '#/connections',
		label: 'page.connections',
		kinds: ['connections'],
		icon: IconCable,
		group: 'observe'
	},
	{
		hash: '#/stats',
		label: 'page.stats',
		kinds: ['stats'],
		icon: IconChartColumn,
		group: 'observe'
	},
	{ hash: '#/hosts', label: 'page.hosts', kinds: ['hosts'], icon: IconServer, group: 'observe' },
	{
		hash: '#/targets',
		label: 'page.targets',
		kinds: ['targets'],
		icon: IconTarget,
		group: 'observe'
	},
	{
		hash: '#/processes',
		label: 'page.processes',
		kinds: ['processes'],
		icon: IconMonitorCog,
		group: 'observe'
	},
	// The tests of the ways, which go out on demand rather than watch what passes.
	{
		hash: LATENCY_ROUTE,
		label: 'page.latency',
		kinds: ['latency'],
		icon: IconGauge,
		group: 'diagnose'
	},
	{
		hash: BANDWIDTH_ROUTE,
		label: 'page.bandwidth',
		kinds: ['bandwidth'],
		icon: IconArrowDownUp,
		group: 'diagnose'
	},
	{
		hash: EXITS_ROUTE,
		label: 'page.exits',
		kinds: ['exits'],
		icon: IconRadar,
		group: 'diagnose'
	},
	...SETTINGS_PAGES.map((section): NavItem => ({
		hash: settingsRoute(section),
		label: SECTION_LABELS[section],
		kinds: ['settings'],
		icon: SECTION_ICONS[section],
		group: 'configure',
		section
	})),
	{ hash: '#/yaml', label: 'page.yaml', kinds: ['yaml'], icon: IconFileCode, group: 'configure' }
];

// The entries in sidebar order, split under their headings.
export const NAV_GROUPS: readonly { group: NavGroup; items: readonly NavItem[] }[] = (
	[null, 'observe', 'diagnose', 'configure'] as const
).map((group) => ({ group, items: NAV_ITEMS.filter((item) => item.group === group) }));

// The entry a route is listed under: a settings route by its section.
export const navCurrent = (item: NavItem, route: Route): boolean =>
	item.kinds.includes(route.kind) &&
	(!item.section || (route.section !== '' && item.section === pageOfSection(route.section)));

const navItemFor = (route: Route): NavItem => NAV_ITEMS.find((item) => navCurrent(item, route))!;

// The editor is titled by its rule and the new-rule page by itself; the rest by their nav entry.
export function pageTitle(route: Route): string {
	if (route.kind === 'rule') return route.name ?? '';
	if (route.kind === 'new') return t('newRule');
	return t(navItemFor(route).label);
}
