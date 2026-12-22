import type { MessageKey } from './en';
import { common } from './zh/common';
import { shell } from './zh/shell';
import { rules } from './zh/rules';
import { urlBuilder } from './zh/urlBuilder';
import { stats } from './zh/stats';
import { overview } from './zh/overview';
import { help } from './zh/help';
import { settings } from './zh/settings';
import { capture } from './zh/capture';
import { compatibility } from './zh/compatibility';
import { ipLocation } from './zh/ipLocation';
import { processes } from './zh/processes';
import { inspect } from './zh/inspect';
import { routing } from './zh/routing';
import { nodes } from './zh/nodes';
import { diagnostics } from './zh/diagnostics';

export const zh = {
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
} satisfies Record<MessageKey, string>;
