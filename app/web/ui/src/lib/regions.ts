// The cloud providers and the regions the region latency test measures, by an endpoint of each provider in each
// region that answers quickly, and the speed test files some providers offer for the bandwidth test.

export type ProviderKey =
	| 'aws'
	| 'azure'
	| 'gcp'
	| 'cloudflare'
	| 'oracle'
	| 'aliyun'
	| 'tencent'
	| 'huawei'
	| 'volcengine'
	| 'vultr'
	| 'hetzner'
	| 'ovh'
	| 'scaleway'
	| 'ionos'
	| 'exoscale'
	| 'yandex'
	| 'selectel'
	| 'vk'
	| 'digitalocean'
	| 'linode'
	| 'ibm'
	| 'naver'
	| 'baidu';

export interface Provider {
	key: ProviderKey;
	name: string;
	// Measured unless the user chose otherwise: the largest clouds abroad and in mainland China.
	default?: boolean;
}

export const PROVIDERS: readonly Provider[] = [
	{ key: 'aws', name: 'AWS', default: true },
	{ key: 'azure', name: 'Azure', default: true },
	{ key: 'gcp', name: 'Google Cloud', default: true },
	{ key: 'cloudflare', name: 'Cloudflare', default: true },
	{ key: 'oracle', name: 'Oracle Cloud' },
	{ key: 'aliyun', name: 'Alibaba Cloud', default: true },
	{ key: 'tencent', name: 'Tencent Cloud', default: true },
	{ key: 'huawei', name: 'Huawei Cloud' },
	{ key: 'volcengine', name: 'Volcengine' },
	{ key: 'vultr', name: 'Vultr' },
	{ key: 'hetzner', name: 'Hetzner' },
	{ key: 'ovh', name: 'OVHcloud' },
	{ key: 'scaleway', name: 'Scaleway' },
	{ key: 'ionos', name: 'IONOS' },
	{ key: 'exoscale', name: 'Exoscale' },
	{ key: 'yandex', name: 'Yandex Cloud' },
	{ key: 'selectel', name: 'Selectel' },
	{ key: 'vk', name: 'VK Cloud' },
	{ key: 'digitalocean', name: 'DigitalOcean' },
	{ key: 'linode', name: 'Akamai (Linode)' },
	{ key: 'ibm', name: 'IBM Cloud' },
	{ key: 'naver', name: 'Naver Cloud' },
	{ key: 'baidu', name: 'Baidu Cloud' }
];

export const DEFAULT_PROVIDERS: readonly ProviderKey[] = PROVIDERS.filter((p) => p.default).map(
	(p) => p.key
);

export type RegionKey =
	| 'cn-north'
	| 'cn-east'
	| 'cn-south'
	| 'cn-west'
	| 'hong-kong'
	| 'taiwan'
	| 'japan'
	| 'korea'
	| 'singapore'
	| 'southeast-asia'
	| 'india'
	| 'middle-east'
	| 'oceania'
	| 'us-west'
	| 'us-central'
	| 'us-east'
	| 'canada'
	| 'mexico'
	| 'south-america'
	| 'uk'
	| 'europe-west'
	| 'europe-central'
	| 'europe-north'
	| 'russia'
	| 'africa';

// The regions, from mainland China outwards; the i18n key region.<key> names each.
export const REGIONS: readonly RegionKey[] = [
	'cn-north',
	'cn-east',
	'cn-south',
	'cn-west',
	'hong-kong',
	'taiwan',
	'japan',
	'korea',
	'singapore',
	'southeast-asia',
	'india',
	'middle-east',
	'oceania',
	'us-west',
	'us-central',
	'us-east',
	'canada',
	'mexico',
	'south-america',
	'uk',
	'europe-west',
	'europe-central',
	'europe-north',
	'russia',
	'africa'
];

// The regions by part of the world, to choose which of them to measure; the i18n key area.<key> names each.
export const REGION_AREAS: readonly { key: string; regions: readonly RegionKey[] }[] = [
	{
		key: 'east-asia',
		regions: ['cn-north', 'cn-east', 'cn-south', 'cn-west', 'hong-kong', 'taiwan', 'japan', 'korea']
	},
	{ key: 'southeast-asia', regions: ['singapore', 'southeast-asia'] },
	{ key: 'south-west-asia', regions: ['india', 'middle-east'] },
	{ key: 'oceania', regions: ['oceania'] },
	{ key: 'north-america', regions: ['us-west', 'us-central', 'us-east', 'canada', 'mexico'] },
	{ key: 'south-america', regions: ['south-america'] },
	{ key: 'europe', regions: ['uk', 'europe-west', 'europe-central', 'europe-north', 'russia'] },
	{ key: 'africa', regions: ['africa'] }
];
export const AREA_KEYS: readonly string[] = REGION_AREAS.map((area) => area.key);
// The key the areas chosen are kept under, shared by every view that goes by region.
export const AREAS_STORAGE_KEY = 'jumpway.regions.areas';

// The regions of the areas chosen, in the order of REGIONS.
export const regionsOf = (areas: readonly string[]): RegionKey[] => {
	const chosen = new Set(
		REGION_AREAS.filter((area) => areas.includes(area.key)).flatMap((area) => area.regions)
	);
	return REGIONS.filter((region) => chosen.has(region));
};

// An endpoint of a provider in a region: url answers at once, download, when given, is a large file to read.
export interface RegionTarget {
	// custom for an address added by hand, which has no region.
	provider: ProviderKey | 'custom';
	region?: RegionKey;
	// The provider's own name of the region, shown beside it.
	zone: string;
	url: string;
	download?: string;
}

const aws = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'aws',
	region,
	zone,
	url: `https://dynamodb.${zone}.amazonaws.com${zone.startsWith('cn-') ? '.cn' : ''}/ping`
});
const aliyun = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'aliyun',
	region,
	zone,
	url: `https://oss-${zone}.aliyuncs.com/`
});
const tencent = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'tencent',
	region,
	zone,
	url: `https://cos.${zone}.myqcloud.com/`
});
// Azure's AI services answer at the region's own host.
const azure = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'azure',
	region,
	zone,
	url: `https://${zone}.api.cognitive.microsoft.com/`
});
// Cloud Run's regional API: Google's nearest edge ends TLS, and the answer comes from the region, so the time to the
// first byte grows with its distance.
const gcp = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'gcp',
	region,
	zone,
	url: `https://${zone}-run.googleapis.com/`
});
const oracle = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'oracle',
	region,
	zone,
	url: `https://objectstorage.${zone}.oraclecloud.com/`
});
const huawei = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'huawei',
	region,
	zone,
	url: `https://obs.${zone}.myhuaweicloud.com/`
});
const volcengine = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'volcengine',
	region,
	zone,
	url: `https://tos-${zone}.volces.com/`
});
const vultr = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'vultr',
	region,
	zone,
	url: `https://${zone}-ping.vultr.com/`,
	download: `https://${zone}-ping.vultr.com/vultr.com.1000MB.bin`
});
const hetzner = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'hetzner',
	region,
	zone,
	url: `https://${zone}-speed.hetzner.com/`,
	download: `https://${zone}-speed.hetzner.com/100MB.bin`
});

// The object storage of the regional providers answers at the region's own host, as that of the large ones does.
const ovh = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'ovh',
	region,
	zone,
	url: `https://s3.${zone}.io.cloud.ovh.${zone.startsWith('us-') ? 'us' : 'net'}/`
});
const scaleway = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'scaleway',
	region,
	zone,
	url: `https://s3.${zone}.scw.cloud/`
});
const ionos = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'ionos',
	region,
	zone,
	url: `https://s3.${zone}.ionoscloud.com/`
});
const exoscale = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'exoscale',
	region,
	zone,
	url: `https://sos-${zone}.exo.io/`
});
const selectel = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'selectel',
	region,
	zone,
	url: `https://s3.${zone}.storage.selcloud.ru/`
});
const vk = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'vk',
	region,
	zone,
	url: `https://hb.${zone}.vkcloud-storage.ru/`
});
const digitalocean = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'digitalocean',
	region,
	zone,
	url: `https://${zone}.digitaloceanspaces.com/`
});
const linode = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'linode',
	region,
	zone,
	url: `https://${zone}.linodeobjects.com/`
});
const ibm = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'ibm',
	region,
	zone,
	url: `https://s3.${zone}.cloud-object-storage.appdomain.cloud/`
});
const naver = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'naver',
	region,
	zone,
	url: `https://${zone}.object.ncloudstorage.com/`
});
const baidu = (region: RegionKey, zone: string): RegionTarget => ({
	provider: 'baidu',
	region,
	zone,
	url: `https://${zone}.bcebos.com/`
});

export const REGION_TARGETS: readonly RegionTarget[] = [
	aws('cn-north', 'cn-north-1'),
	aliyun('cn-north', 'cn-beijing'),
	aliyun('cn-north', 'cn-zhangjiakou'),
	aliyun('cn-north', 'cn-huhehaote'),
	aliyun('cn-north', 'cn-wulanchabu'),
	aliyun('cn-north', 'cn-qingdao'),
	tencent('cn-north', 'ap-beijing'),
	huawei('cn-north', 'cn-north-4'),
	huawei('cn-north', 'cn-north-1'),
	huawei('cn-north', 'cn-north-9'),
	huawei('cn-north', 'cn-east-5'),
	volcengine('cn-north', 'cn-beijing'),
	volcengine('cn-north', 'cn-beijing2'),
	volcengine('cn-north', 'cn-wulanchabu'),
	aliyun('cn-east', 'cn-shanghai'),
	aliyun('cn-east', 'cn-hangzhou'),
	tencent('cn-east', 'ap-shanghai'),
	tencent('cn-east', 'ap-nanjing'),
	huawei('cn-east', 'cn-east-3'),
	huawei('cn-east', 'cn-east-2'),
	huawei('cn-east', 'cn-east-4'),
	volcengine('cn-east', 'cn-shanghai'),
	aliyun('cn-south', 'cn-shenzhen'),
	aliyun('cn-south', 'cn-guangzhou'),
	aliyun('cn-south', 'cn-heyuan'),
	tencent('cn-south', 'ap-guangzhou'),
	huawei('cn-south', 'cn-south-1'),
	huawei('cn-south', 'cn-south-4'),
	volcengine('cn-south', 'cn-guangzhou'),
	aws('cn-west', 'cn-northwest-1'),
	aliyun('cn-west', 'cn-chengdu'),
	aliyun('cn-west', 'cn-wuhan-lr'),
	tencent('cn-west', 'ap-chengdu'),
	tencent('cn-west', 'ap-chongqing'),
	huawei('cn-west', 'cn-southwest-2'),
	aws('hong-kong', 'ap-east-1'),
	azure('hong-kong', 'eastasia'),
	gcp('hong-kong', 'asia-east2'),
	aliyun('hong-kong', 'cn-hongkong'),
	tencent('hong-kong', 'ap-hongkong'),
	huawei('hong-kong', 'ap-southeast-1'),
	volcengine('hong-kong', 'cn-hongkong'),
	aws('taiwan', 'ap-east-2'),
	azure('taiwan', 'taiwannorth'),
	gcp('taiwan', 'asia-east1'),
	aws('japan', 'ap-northeast-1'),
	aws('japan', 'ap-northeast-3'),
	azure('japan', 'japaneast'),
	azure('japan', 'japanwest'),
	gcp('japan', 'asia-northeast1'),
	gcp('japan', 'asia-northeast2'),
	oracle('japan', 'ap-tokyo-1'),
	oracle('japan', 'ap-osaka-1'),
	aliyun('japan', 'ap-northeast-1'),
	tencent('japan', 'ap-tokyo'),
	vultr('japan', 'hnd-jp'),
	vultr('japan', 'osk-jp'),
	aws('korea', 'ap-northeast-2'),
	azure('korea', 'koreacentral'),
	gcp('korea', 'asia-northeast3'),
	oracle('korea', 'ap-seoul-1'),
	oracle('korea', 'ap-chuncheon-1'),
	aliyun('korea', 'ap-northeast-2'),
	tencent('korea', 'ap-seoul'),
	vultr('korea', 'sel-kor'),
	aws('singapore', 'ap-southeast-1'),
	azure('singapore', 'southeastasia'),
	gcp('singapore', 'asia-southeast1'),
	oracle('singapore', 'ap-singapore-1'),
	oracle('singapore', 'ap-singapore-2'),
	oracle('singapore', 'ap-batam-1'),
	aliyun('singapore', 'ap-southeast-1'),
	tencent('singapore', 'ap-singapore'),
	huawei('singapore', 'ap-southeast-3'),
	volcengine('singapore', 'ap-southeast-1'),
	vultr('singapore', 'sgp'),
	hetzner('singapore', 'sin'),
	aws('southeast-asia', 'ap-southeast-3'),
	aws('southeast-asia', 'ap-southeast-5'),
	aws('southeast-asia', 'ap-southeast-7'),
	azure('southeast-asia', 'indonesiacentral'),
	azure('southeast-asia', 'malaysiawest'),
	gcp('southeast-asia', 'asia-southeast2'),
	gcp('southeast-asia', 'asia-southeast3'),
	aliyun('southeast-asia', 'ap-southeast-5'),
	aliyun('southeast-asia', 'ap-southeast-3'),
	aliyun('southeast-asia', 'ap-southeast-7'),
	aliyun('southeast-asia', 'ap-southeast-6'),
	tencent('southeast-asia', 'ap-jakarta'),
	tencent('southeast-asia', 'ap-bangkok'),
	huawei('southeast-asia', 'ap-southeast-4'),
	huawei('southeast-asia', 'ap-southeast-2'),
	huawei('southeast-asia', 'ap-southeast-5'),
	volcengine('southeast-asia', 'ap-southeast-3'),
	aws('india', 'ap-south-1'),
	aws('india', 'ap-south-2'),
	azure('india', 'centralindia'),
	azure('india', 'southindia'),
	azure('india', 'jioindiawest'),
	azure('india', 'jioindiacentral'),
	gcp('india', 'asia-south1'),
	gcp('india', 'asia-south2'),
	oracle('india', 'ap-mumbai-1'),
	oracle('india', 'ap-hyderabad-1'),
	vultr('india', 'bom-in'),
	vultr('india', 'del-in'),
	vultr('india', 'blr-in'),
	aws('middle-east', 'me-central-1'),
	aws('middle-east', 'il-central-1'),
	azure('middle-east', 'uaenorth'),
	azure('middle-east', 'qatarcentral'),
	gcp('middle-east', 'me-central1'),
	gcp('middle-east', 'me-central2'),
	gcp('middle-east', 'me-west1'),
	oracle('middle-east', 'me-dubai-1'),
	oracle('middle-east', 'me-abudhabi-1'),
	oracle('middle-east', 'me-jeddah-1'),
	oracle('middle-east', 'me-riyadh-1'),
	oracle('middle-east', 'il-jerusalem-1'),
	aliyun('middle-east', 'me-east-1'),
	aliyun('middle-east', 'me-central-1'),
	huawei('middle-east', 'me-east-1'),
	huawei('middle-east', 'tr-west-1'),
	vultr('middle-east', 'tlv-il'),
	aws('oceania', 'ap-southeast-2'),
	aws('oceania', 'ap-southeast-4'),
	aws('oceania', 'ap-southeast-6'),
	azure('oceania', 'australiaeast'),
	azure('oceania', 'newzealandnorth'),
	gcp('oceania', 'australia-southeast1'),
	gcp('oceania', 'australia-southeast2'),
	oracle('oceania', 'ap-sydney-1'),
	oracle('oceania', 'ap-melbourne-1'),
	vultr('oceania', 'syd-au'),
	vultr('oceania', 'mel-au'),
	aws('us-west', 'us-west-1'),
	aws('us-west', 'us-west-2'),
	azure('us-west', 'westus'),
	azure('us-west', 'westus2'),
	azure('us-west', 'westus3'),
	gcp('us-west', 'us-west1'),
	gcp('us-west', 'us-west2'),
	gcp('us-west', 'us-west3'),
	gcp('us-west', 'us-west4'),
	oracle('us-west', 'us-sanjose-1'),
	oracle('us-west', 'us-phoenix-1'),
	aliyun('us-west', 'us-west-1'),
	tencent('us-west', 'na-siliconvalley'),
	vultr('us-west', 'lax-ca-us'),
	vultr('us-west', 'sjo-ca-us'),
	vultr('us-west', 'wa-us'),
	vultr('us-west', 'hon-hi-us'),
	hetzner('us-west', 'hil'),
	azure('us-central', 'centralus'),
	azure('us-central', 'northcentralus'),
	azure('us-central', 'southcentralus'),
	azure('us-central', 'westcentralus'),
	gcp('us-central', 'us-central1'),
	gcp('us-central', 'us-south1'),
	oracle('us-central', 'us-chicago-1'),
	vultr('us-central', 'il-us'),
	vultr('us-central', 'tx-us'),
	aws('us-east', 'us-east-1'),
	aws('us-east', 'us-east-2'),
	azure('us-east', 'eastus'),
	azure('us-east', 'eastus2'),
	gcp('us-east', 'us-east4'),
	gcp('us-east', 'us-east1'),
	gcp('us-east', 'us-east5'),
	oracle('us-east', 'us-ashburn-1'),
	aliyun('us-east', 'us-east-1'),
	tencent('us-east', 'na-ashburn'),
	vultr('us-east', 'nj-us'),
	vultr('us-east', 'ga-us'),
	vultr('us-east', 'fl-us'),
	hetzner('us-east', 'ash'),
	aws('canada', 'ca-central-1'),
	aws('canada', 'ca-west-1'),
	azure('canada', 'canadacentral'),
	azure('canada', 'canadaeast'),
	gcp('canada', 'northamerica-northeast1'),
	gcp('canada', 'northamerica-northeast2'),
	oracle('canada', 'ca-toronto-1'),
	oracle('canada', 'ca-montreal-1'),
	vultr('canada', 'tor-ca'),
	aws('mexico', 'mx-central-1'),
	gcp('mexico', 'northamerica-south1'),
	oracle('mexico', 'mx-queretaro-1'),
	oracle('mexico', 'mx-monterrey-1'),
	huawei('mexico', 'la-north-2'),
	huawei('mexico', 'na-mexico-1'),
	vultr('mexico', 'mex-mx'),
	aws('south-america', 'sa-east-1'),
	azure('south-america', 'brazilsouth'),
	gcp('south-america', 'southamerica-east1'),
	gcp('south-america', 'southamerica-west1'),
	oracle('south-america', 'sa-saopaulo-1'),
	oracle('south-america', 'sa-vinhedo-1'),
	oracle('south-america', 'sa-santiago-1'),
	oracle('south-america', 'sa-valparaiso-1'),
	oracle('south-america', 'sa-bogota-1'),
	tencent('south-america', 'sa-saopaulo'),
	huawei('south-america', 'sa-brazil-1'),
	huawei('south-america', 'la-south-2'),
	vultr('south-america', 'sao-br'),
	vultr('south-america', 'scl-cl'),
	aws('uk', 'eu-west-2'),
	azure('uk', 'uksouth'),
	azure('uk', 'ukwest'),
	gcp('uk', 'europe-west2'),
	oracle('uk', 'uk-london-1'),
	oracle('uk', 'uk-cardiff-1'),
	aliyun('uk', 'eu-west-1'),
	vultr('uk', 'lon-gb'),
	vultr('uk', 'man-uk'),
	aws('europe-west', 'eu-west-1'),
	aws('europe-west', 'eu-west-3'),
	aws('europe-west', 'eu-south-2'),
	azure('europe-west', 'westeurope'),
	azure('europe-west', 'northeurope'),
	azure('europe-west', 'francecentral'),
	azure('europe-west', 'spaincentral'),
	gcp('europe-west', 'europe-west1'),
	gcp('europe-west', 'europe-west4'),
	gcp('europe-west', 'europe-west9'),
	gcp('europe-west', 'europe-southwest1'),
	oracle('europe-west', 'eu-amsterdam-1'),
	oracle('europe-west', 'eu-paris-1'),
	oracle('europe-west', 'eu-marseille-1'),
	oracle('europe-west', 'eu-madrid-1'),
	vultr('europe-west', 'ams-nl'),
	vultr('europe-west', 'par-fr'),
	vultr('europe-west', 'mad-es'),
	aws('europe-central', 'eu-central-1'),
	aws('europe-central', 'eu-central-2'),
	aws('europe-central', 'eu-south-1'),
	azure('europe-central', 'germanywestcentral'),
	azure('europe-central', 'switzerlandnorth'),
	azure('europe-central', 'switzerlandwest'),
	azure('europe-central', 'italynorth'),
	azure('europe-central', 'polandcentral'),
	gcp('europe-central', 'europe-west3'),
	gcp('europe-central', 'europe-west10'),
	gcp('europe-central', 'europe-west6'),
	gcp('europe-central', 'europe-west8'),
	gcp('europe-central', 'europe-west12'),
	gcp('europe-central', 'europe-central2'),
	oracle('europe-central', 'eu-frankfurt-1'),
	oracle('europe-central', 'eu-zurich-1'),
	oracle('europe-central', 'eu-milan-1'),
	aliyun('europe-central', 'eu-central-1'),
	tencent('europe-central', 'eu-frankfurt'),
	vultr('europe-central', 'fra-de'),
	vultr('europe-central', 'waw-pl'),
	hetzner('europe-central', 'fsn1'),
	hetzner('europe-central', 'nbg1'),
	aws('europe-north', 'eu-north-1'),
	azure('europe-north', 'swedencentral'),
	azure('europe-north', 'norwayeast'),
	gcp('europe-north', 'europe-north1'),
	gcp('europe-north', 'europe-north2'),
	oracle('europe-north', 'eu-stockholm-1'),
	vultr('europe-north', 'sto-se'),
	hetzner('europe-north', 'hel1'),
	aws('africa', 'af-south-1'),
	azure('africa', 'southafricanorth'),
	gcp('africa', 'africa-south1'),
	oracle('africa', 'af-johannesburg-1'),
	huawei('africa', 'af-south-1'),
	huawei('africa', 'af-north-1'),
	vultr('africa', 'jnb-za'),
	// The regional providers, after the large ones, whose first endpoint stands for its region in a quick look.
	ovh('europe-west', 'gra'),
	ovh('europe-west', 'rbx'),
	ovh('europe-west', 'sbg'),
	ovh('europe-west', 'eu-west-par'),
	ovh('europe-central', 'de'),
	ovh('europe-central', 'waw'),
	ovh('europe-central', 'eu-south-mil'),
	ovh('uk', 'uk'),
	ovh('canada', 'bhs'),
	ovh('canada', 'ca-east-tor'),
	ovh('us-east', 'us-east-va'),
	ovh('us-west', 'us-west-or'),
	ovh('singapore', 'sgp'),
	ovh('oceania', 'ap-southeast-syd'),
	ovh('india', 'ap-south-mum'),
	scaleway('europe-west', 'fr-par'),
	scaleway('europe-west', 'nl-ams'),
	scaleway('europe-central', 'pl-waw'),
	ionos('europe-central', 'eu-central-1'),
	ionos('europe-central', 'eu-central-2'),
	ionos('europe-central', 'eu-central-3'),
	ionos('europe-central', 'eu-central-4'),
	ionos('europe-west', 'eu-south-2'),
	ionos('us-central', 'us-central-1'),
	exoscale('europe-central', 'ch-gva-2'),
	exoscale('europe-central', 'ch-dk-2'),
	exoscale('europe-central', 'de-fra-1'),
	exoscale('europe-central', 'de-muc-1'),
	exoscale('europe-central', 'at-vie-1'),
	exoscale('europe-central', 'at-vie-2'),
	exoscale('europe-central', 'bg-sof-1'),
	exoscale('europe-central', 'hr-zag-1'),
	selectel('russia', 'ru-1'),
	selectel('russia', 'ru-7'),
	selectel('russia', 'ru-3'),
	vk('russia', 'ru-msk'),
	vk('russia', 'kz-ast'),
	digitalocean('us-east', 'nyc3'),
	digitalocean('us-east', 'atl1'),
	digitalocean('us-west', 'sfo3'),
	digitalocean('us-west', 'sfo2'),
	digitalocean('canada', 'tor1'),
	digitalocean('uk', 'lon1'),
	digitalocean('europe-west', 'ams3'),
	digitalocean('europe-central', 'fra1'),
	digitalocean('singapore', 'sgp1'),
	digitalocean('india', 'blr1'),
	digitalocean('oceania', 'syd1'),
	linode('us-east', 'us-east-1'),
	linode('us-east', 'us-iad-1'),
	linode('us-east', 'us-southeast-1'),
	linode('us-east', 'us-mia-1'),
	linode('us-central', 'us-ord-1'),
	linode('us-west', 'us-lax-1'),
	linode('us-west', 'us-sea-1'),
	linode('south-america', 'br-gru-1'),
	linode('uk', 'gb-lon-1'),
	linode('europe-west', 'fr-par-1'),
	linode('europe-west', 'nl-ams-1'),
	linode('europe-west', 'es-mad-1'),
	linode('europe-central', 'eu-central-1'),
	linode('europe-central', 'it-mil-1'),
	linode('europe-north', 'se-sto-1'),
	linode('japan', 'jp-osa-1'),
	linode('singapore', 'ap-south-1'),
	linode('southeast-asia', 'id-cgk-1'),
	linode('india', 'in-maa-1'),
	linode('oceania', 'au-mel-1'),
	ibm('us-east', 'us-east'),
	ibm('us-central', 'us-south'),
	ibm('canada', 'ca-tor'),
	ibm('canada', 'ca-mon'),
	ibm('south-america', 'br-sao'),
	ibm('uk', 'eu-gb'),
	ibm('europe-west', 'eu-es'),
	ibm('europe-central', 'eu-de'),
	ibm('japan', 'jp-tok'),
	ibm('japan', 'jp-osa'),
	ibm('oceania', 'au-syd'),
	naver('korea', 'kr'),
	naver('japan', 'jp'),
	naver('singapore', 'sg'),
	naver('europe-central', 'de'),
	baidu('cn-north', 'bj'),
	baidu('cn-north', 'bd'),
	baidu('cn-north', 'yq'),
	baidu('cn-east', 'su'),
	baidu('cn-east', 'nj'),
	baidu('cn-south', 'gz'),
	baidu('cn-west', 'fwh'),
	baidu('cn-west', 'cd'),
	baidu('hong-kong', 'hkg'),
	// Yandex Cloud keeps one address a country; Selectel offers a file to download as well.
	{
		provider: 'yandex',
		region: 'russia',
		zone: 'ru-central1',
		url: 'https://storage.yandexcloud.net/'
	},
	{ provider: 'yandex', region: 'russia', zone: 'kz1', url: 'https://storage.yandexcloud.kz/' },
	{
		provider: 'selectel',
		region: 'russia',
		zone: 'speedtest',
		url: 'https://speedtest.selectel.ru/',
		download: 'https://speedtest.selectel.ru/100MB'
	}
];

// The networks that answer from their data center nearest the client, wherever it is: no region of their own, they
// tell how near the way's exit is to the closest edge, which sites behind them are served from.
export const ANYCAST_TARGETS: readonly RegionTarget[] = [
	{ provider: 'cloudflare', zone: 'anycast', url: 'https://www.cloudflare.com/cdn-cgi/trace' },
	{ provider: 'gcp', zone: 'edge', url: 'https://www.gstatic.com/generate_204' }
];

export const providerName = (key: string): string =>
	PROVIDERS.find((provider) => provider.key === key)?.name ?? key;

// A source of the bandwidth test: Cloudflare's, which answers from its nearest data center and takes uploads, or the
// file of a provider in a region, downloads alone.
export interface BandwidthSource {
	key: string;
	provider: string;
	region?: RegionKey;
	// The file downloaded; absent for Cloudflare's, which the server asks for the size it wants.
	download?: string;
	upload: boolean;
}

export const CLOUDFLARE_SOURCE: BandwidthSource = {
	key: 'cloudflare',
	provider: 'Cloudflare',
	upload: true
};

export const BANDWIDTH_SOURCES: readonly BandwidthSource[] = [
	CLOUDFLARE_SOURCE,
	...REGION_TARGETS.filter((target) => target.download).map((target) => ({
		key: target.provider + ':' + target.zone,
		provider: providerName(target.provider),
		region: target.region,
		download: target.download,
		upload: false
	}))
];
