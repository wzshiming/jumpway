import type { Page } from '@playwright/test';
import { expect } from '../fixtures/test.ts';

// Locators and checks shared by the specs of the application shell, the overview and the settings.

export const heading = (page: Page) => page.getByRole('heading', { level: 1 });
export const nav = (page: Page) => page.getByRole('navigation', { name: /Navigation|导航/ });
export const kpi = (page: Page, name: string) => page.locator(`[data-kpi="${name}"]`);

// Sidebar labels wrap onto at most two lines inside the 224px column; nothing is clipped.
export async function expectNavLabelsFit(page: Page, labels: string[]) {
	const links = nav(page).getByRole('link');
	await expect(links).toHaveText(labels);
	const problems = await links.evaluateAll((elements) =>
		elements.flatMap((link) => {
			const out: string[] = [];
			const label = link.textContent?.trim();
			const style = getComputedStyle(link);
			const lineHeight = parseFloat(style.lineHeight) || parseFloat(style.fontSize) * 1.5;
			const box = link.getBoundingClientRect();
			const column = link.closest('aside, dialog')!.getBoundingClientRect();
			if (link.scrollWidth > link.clientWidth + 1)
				out.push(`${label} clipped ${link.scrollWidth}/${link.clientWidth}`);
			if (box.height > lineHeight * 2 + 13) out.push(`${label} taller than two lines`);
			if (box.right > column.right + 1 || box.left < column.left - 1)
				out.push(`${label} outside the sidebar`);
			return out;
		})
	);
	expect(problems).toEqual([]);
}

export const EN_LABELS = [
	'Rules',
	'Nodes',
	'Lists',
	'Connections',
	'Traffic by Rule',
	'Proxy Servers',
	'Destinations',
	'Processes',
	'Latency Test',
	'Bandwidth Test',
	'Exit Check',
	'Web UI',
	'Language',
	'Launch at startup',
	'IP',
	'No proxy',
	'System proxy',
	'UDP',
	'DNS',
	'Fake IP',
	'TUN',
	'TPROXY',
	'Compatibility',
	'IP location',
	'Defaults',
	'Authorization',
	'Config File'
];
export const ZH_LABELS = [
	'规则',
	'节点',
	'列表',
	'活动连接',
	'规则流量',
	'代理服务器',
	'访问目标',
	'本机进程',
	'延迟测试',
	'带宽测试',
	'出口检测',
	'Web UI',
	'语言',
	'开机启动',
	'IP',
	'不走代理',
	'系统代理',
	'UDP',
	'DNS',
	'Fake IP',
	'TUN',
	'TPROXY',
	'兼容',
	'IP 归属地',
	'默认设置',
	'管理员授权',
	'配置文件'
];
