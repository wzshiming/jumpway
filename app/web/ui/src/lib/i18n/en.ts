// English messages, one file per area under ./en; area files must not share keys.
import { common } from './en/common';
import { shell } from './en/shell';
import { rules } from './en/rules';
import { urlBuilder } from './en/urlBuilder';
import { stats } from './en/stats';
import { overview } from './en/overview';
import { help } from './en/help';
import { settings } from './en/settings';
import { capture } from './en/capture';
import { compatibility } from './en/compatibility';
import { ipLocation } from './en/ipLocation';
import { processes } from './en/processes';
import { inspect } from './en/inspect';
import { routing } from './en/routing';
import { nodes } from './en/nodes';
import { diagnostics } from './en/diagnostics';

export const en = {
	...common,
	...shell,
	...rules,
	...urlBuilder,
	...stats,
	...overview,
	...help,
	...settings,
	...capture,
	...compatibility,
	...ipLocation,
	...processes,
	...inspect,
	...routing,
	...nodes,
	...diagnostics
};

export type MessageKey = keyof typeof en;
