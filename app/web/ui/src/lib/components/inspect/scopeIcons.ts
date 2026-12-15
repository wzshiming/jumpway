import type { Component } from 'svelte';
import IconAsterisk from '~icons/lucide/asterisk';
import IconBuilding from '~icons/lucide/building-2';
import IconCable from '~icons/lucide/cable';
import IconHouse from '~icons/lucide/house';
import IconLaptop from '~icons/lucide/laptop';
import IconRadio from '~icons/lucide/radio';
import IconRadioTower from '~icons/lucide/radio-tower';
import type { GeoScope } from '../../types';

// The icon of each kind of non-public address.
export const SCOPE_ICONS: Record<Exclude<GeoScope, 'public'>, Component> = {
	loopback: IconLaptop,
	private: IconHouse,
	'link-local': IconCable,
	shared: IconBuilding,
	multicast: IconRadio,
	unspecified: IconAsterisk,
	broadcast: IconRadioTower
};
