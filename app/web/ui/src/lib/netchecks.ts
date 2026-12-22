import type { SourceExit } from './types';

// What kind of network an address is of, by the name of its ISP or AS: a data center's, as of a VPS or a cloud,
// which many sites treat with suspicion, or an access network's, of homes and phones.
export type IPKind = 'datacenter' | 'isp' | 'unknown';

const DATACENTER =
	/amazon|\baws\b|google|microsoft|azure|digitalocean|linode|akamai|vultr|choopa|constant ?company|\bovh|hetzner|alibaba|aliyun|tencent|oracle|cloudflare|leaseweb|contabo|m247|datacamp|hosting|\bhost|server|cloud|data ?cent|\bidc\b|colo|\bvps\b|cdn77|g-?core|zenlayer|psychz|quadranet|it7|dmit|racknerd|buyvm|frantech|kamatera|scaleway|ionos|hostinger|ucloud|huawei|阿里|腾讯|数据中心|机房|云/i;
const ACCESS =
	/telecom|unicom|mobile|comcast|verizon|at&t|charter|spectrum|\bcox\b|kddi|ntt|softbank|\bbt\b|vodafone|orange|telekom|chinanet|cmnet|broadband|cable|fiber|fibre|\bdsl|residential|wireless|telstra|optus|rogers|bell|telus|hinet|chunghwa|pccw|hkbn|singtel|starhub|電信|电信|联通|移动|广电|鹏博士|长城宽带/i;

export function ipKind(org: string | null | undefined): IPKind {
	if (!org) return 'unknown';
	if (DATACENTER.test(org)) return 'datacenter';
	if (ACCESS.test(org)) return 'isp';
	return 'unknown';
}

// Where an address service is, as the exit check names it: one served from everywhere, or one in an area, the
// same areas the views by region go by.
export const EXIT_REGIONS = [
	'global',
	'east-asia',
	'southeast-asia',
	'south-west-asia',
	'oceania',
	'north-america',
	'south-america',
	'europe',
	'africa'
] as const;
// The key the regions to ask are kept under.
export const EXIT_REGIONS_KEY = 'jumpway.exits.regions';
export type ExitRegion = (typeof EXIT_REGIONS)[number];

export const exitRegion = (source: Pick<SourceExit, 'region'>): ExitRegion =>
	(EXIT_REGIONS as readonly string[]).includes(source.region ?? '')
		? (source.region as ExitRegion)
		: 'global';

// The host of an address a STUN server saw, without its port: 203.0.113.7:4000, or [2001:db8::7]:4000.
export function mappedHost(mapped: string): string {
	const bracket = mapped.match(/^\[(.+)\]:\d+$/);
	if (bracket) return bracket[1];
	const at = mapped.lastIndexOf(':');
	return at > 0 && mapped.indexOf(':') === at ? mapped.slice(0, at) : mapped;
}
