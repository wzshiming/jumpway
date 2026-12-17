import type { Page } from '@playwright/test';
import { expect, test } from './fixtures/test.ts';

// Leaving a page while its poll is in flight abandons the read. That must neither break the next
// page nor count as a failed request (see fixtures/test.ts), whichever page comes next.

async function leaveDuringPoll(
	page: Page,
	api: import('./mockApi.ts').MockApi,
	from: string,
	to: string
) {
	await page.goto('/' + from);
	await expect(page.getByRole('heading', { level: 1 })).not.toHaveText('');
	// The overview polls the rules' totals; the statistics pages, the whole snapshot.
	const path =
		from === '#/processes'
			? '/apis/processes'
			: from === '#/'
				? '/apis/stats/summary'
				: '/apis/stats';
	let release!: () => void;
	api.delay.set('GET ' + path, new Promise<void>((resolve) => (release = resolve)));
	await page.waitForRequest('**' + path);
	await page.evaluate((hash) => (location.hash = hash), to);
	release();
}

for (const [from, to, heading] of [
	['#/stats', '#/hosts', 'Proxy Servers'],
	['#/', '#/new', 'New rule'],
	['#/processes', '#/settings', 'Web UI']
] as const)
	test(`leaving ${from} for ${to} with a poll in flight`, async ({ page, api }) => {
		await leaveDuringPoll(page, api, from, to);
		await expect(page.getByRole('heading', { level: 1 })).toHaveText(heading);
	});
