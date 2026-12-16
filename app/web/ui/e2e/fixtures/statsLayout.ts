import { expect, type Page } from '@playwright/test';

// Layout assertions shared by the statistics, hosts and connections specs (and the rule
// screenshots): everything fits, nothing overflows, and the columns of every item line up.

// Connection items: identity, client, traffic and duration are fully visible, every item names
// each of the eight traffic values exactly once with a visible label and value in four columns
// of two, and every expanded detail adds only what the item lacks: the start time and the path,
// no metric, connection counts, latency, failures or client.
export async function expectConnectionsFit(page: Page, name: string) {
	await expectMetricsFit(page, name);
	const report = await page.evaluate(() => {
		const out: string[] = [];
		const main = document.getElementById('main')!;
		const visible = (element: Element) => {
			const box = element.getBoundingClientRect();
			return box.width > 0 && box.height > 0 && getComputedStyle(element).visibility !== 'hidden';
		};
		for (const row of main.querySelectorAll<HTMLElement>('[data-connection]')) {
			const id = row.dataset.connection;
			const details = document.getElementById(`connection-details-${id}`);
			const metrics = Array.from(row.querySelectorAll<HTMLElement>('[data-metric]')).filter(
				(element) => !details?.contains(element)
			);
			const keys = metrics.map((element) => element.dataset.metric);
			if (keys.length !== 8 || new Set(keys).size !== 8) out.push(`${id} row metrics ${keys}`);
			for (const metric of metrics) {
				const label = metric.closest('[data-column]')?.querySelector('dt');
				if (!label || !visible(label) || !visible(metric) || !metric.textContent?.trim())
					out.push(`${id} ${metric.dataset.metric} lacks a visible label or value`);
			}
			const columns = Array.from(row.querySelectorAll('[data-traffic] [data-column]'))
				.filter((column) => !details?.contains(column))
				.map((column) => column.querySelectorAll('[data-metric]').length);
			if (columns.join() !== '2,2,2,2') out.push(`${id} values per column ${columns}`);
			if (!details) continue;
			if (details.querySelector('[data-metric], [data-traffic]'))
				out.push(`${details.id} repeats traffic`);
			if (details.querySelector('[data-connections], [data-latency], [data-failures]'))
				out.push(`${details.id} shows connection meta`);
			if (details.querySelector('[data-client], [data-client-address]'))
				out.push(`${details.id} repeats the client`);
			const facts = details.querySelectorAll('[data-connection-facts] dt').length;
			if (facts !== 2) out.push(`${details.id} has ${facts} facts`);
		}
		return out.slice(0, 8);
	});
	expect(report, name).toEqual([]);
}

// Every label and value of the bands and connection items is fully visible: nothing is clipped
// inside its box and nothing sticks out of #main's width. Every rule and host item, collapsed or
// not, shows its own eight traffic values with visible labels plus connections, latency and
// failures outside its expansion.
export async function expectMetricsFit(page: Page, name: string) {
	const clipped = await page.evaluate(() => {
		const main = document.getElementById('main')!;
		const limit = main.getBoundingClientRect().right + 1;
		return Array.from(
			main.querySelectorAll(
				'[data-traffic] dt, [data-traffic] dd, [data-connections] dd, [data-latency] dd, [data-failures] dd, [data-address], [data-endpoint], [data-endpoints], [data-host-name], [data-usage] a, [data-use], [data-mode], [data-target-address], [data-via], [data-evicted], [data-connection] [data-target], [data-connection] [data-client], [data-connection] [data-rule-link], [data-connection] [data-metric], [data-connection] [data-duration], [data-connection-facts] dt, [data-connection-facts] dd'
			)
		)
			.filter((element) => {
				const box = element.getBoundingClientRect();
				return (
					box.width > 0 && (element.scrollWidth > element.clientWidth + 1 || box.right > limit)
				);
			})
			.slice(0, 8)
			.map(
				(element) =>
					`${element.tagName}[${element.getAttribute('data-metric') ?? element.className.toString().slice(0, 40)}] "${element.textContent?.trim().slice(0, 40)}" scroll=${element.scrollWidth}/${element.clientWidth} right=${Math.round(element.getBoundingClientRect().right)}`
			);
	});
	expect(clipped, name).toEqual([]);
	const items = await page.evaluate(() => {
		const out: string[] = [];
		const visible = (element: Element | null | undefined) => {
			const box = element?.getBoundingClientRect();
			return !!box && box.width > 0 && box.height > 0 && !!element?.textContent?.trim();
		};
		for (const item of document.querySelectorAll<HTMLElement>(
			'article[data-rule], article[data-host]'
		)) {
			const id = item.dataset.rule ?? item.dataset.host;
			const controls = item.querySelector('[data-header-toggle]')?.getAttribute('aria-controls');
			const details = controls ? document.getElementById(controls) : null;
			const own = (selector: string) =>
				Array.from(item.querySelectorAll<HTMLElement>(selector)).filter(
					(element) => !details?.contains(element)
				);
			const metrics = own('[data-metric]');
			const keys = metrics.map((element) => element.dataset.metric);
			if (keys.length !== 8 || new Set(keys).size !== 8) out.push(`${id} own metrics ${keys}`);
			for (const metric of metrics) {
				if (!visible(metric.closest('[data-column]')?.querySelector('dt')) || !visible(metric))
					out.push(`${id} ${metric.dataset.metric} lacks a visible label or value`);
			}
			for (const meta of ['[data-connections]', '[data-latency]', '[data-failures]']) {
				const cells = own(meta);
				if (cells.length !== 1 || !visible(cells[0].querySelector('dd')))
					out.push(`${id} ${meta} ×${cells.length}`);
			}
		}
		return out.slice(0, 8);
	});
	expect(items, name).toEqual([]);
}

// The matrix holds still whatever the numbers: within every item's own band the upload and
// download values of one counter start at the same x, every column's edges are the same in
// every item on the page, and the connections / latency / failures cells sit on the first three
// of those columns. Measured on the items' own bands (not the nested hop and endpoint bands).
export async function expectColumnsAligned(page: Page, name: string) {
	const report = await page.evaluate(() => {
		const out: string[] = [];
		const round = (value: number) => Math.round(value * 2) / 2;
		const edges = new Map<string, { left: number; right: number; item: string }>();
		const bands = Array.from(
			document.querySelectorAll<HTMLElement>(
				'article[data-rule] [data-traffic], article[data-host] [data-traffic], article[data-connection] [data-traffic]'
			)
		).filter(
			(band) => !band.closest('[data-hop-stats], [data-url], [data-target], [data-endpoint-row]')
		);
		if (bands.length < 2) out.push(`only ${bands.length} bands`);
		for (const band of bands) {
			const item = band.closest<HTMLElement>('article')!;
			const id = item.dataset.rule ?? item.dataset.host ?? item.dataset.connection ?? '?';
			const columns = Array.from(band.querySelectorAll<HTMLElement>('[data-column]'));
			if (columns.length !== 4) out.push(`${id} has ${columns.length} columns`);
			const lefts: number[] = [];
			for (const column of columns) {
				const key = column.dataset.column!;
				const values = Array.from(column.querySelectorAll<HTMLElement>('[data-metric]'));
				const starts = values.map((value) => round(value.getBoundingClientRect().left));
				if (new Set(starts).size !== 1) out.push(`${id} ${key} values start at ${starts}`);
				const box = column.getBoundingClientRect();
				lefts.push(round(box.left));
				const seen = edges.get(key);
				if (!seen) edges.set(key, { left: round(box.left), right: round(box.right), item: id });
				else if (Math.abs(seen.left - box.left) > 0.5 || Math.abs(seen.right - box.right) > 0.5)
					out.push(
						`${id} ${key} spans ${round(box.left)}..${round(box.right)}, ${seen.item} ${seen.left}..${seen.right}`
					);
			}
			const meta = ['connections', 'latency', 'failures']
				.map(
					(cell) =>
						[cell, item.querySelector<HTMLElement>(`[data-stats] > dl > [data-${cell}]`)] as const
				)
				.filter((entry): entry is readonly [string, HTMLElement] => entry[1] !== null);
			meta.forEach(([cell, element], index) => {
				const left = round(element.getBoundingClientRect().left);
				if (index < lefts.length && left !== lefts[index])
					out.push(`${id} ${cell} at ${left}, column at ${lefts[index]}`);
			});
		}
		return out.slice(0, 8);
	});
	expect(report, name).toEqual([]);
}

export async function expectNoDocumentOverflow(page: Page, name: string) {
	const overflow = await page.evaluate(() => ({
		scrollWidth: document.getElementById('main')!.scrollWidth,
		clientWidth: document.getElementById('main')!.clientWidth,
		wide: Array.from(document.querySelectorAll('body *'))
			.filter(
				(element) =>
					element.getBoundingClientRect().right > document.documentElement.clientWidth + 1
			)
			.slice(0, 8)
			.map(
				(element) =>
					element.tagName +
					'.' +
					element.className.toString().slice(0, 60) +
					' right=' +
					Math.round(element.getBoundingClientRect().right)
			)
	}));
	expect(overflow.scrollWidth, `${name} ${overflow.wide.join(' | ')}`).toBeLessThanOrEqual(
		overflow.clientWidth
	);
}

// The header cells of every item on the page share their column edges: identity, detail, the
// summary (where the page has one) and the chevron start and end at the same x in every item,
// whatever the names, durations and actions inside them. Connection clients start together and
// their durations line up on the edge nearest the action; the actions share both edges.
export async function expectHeadersAligned(page: Page, name: string) {
	const report = await page.evaluate(() => {
		const out: string[] = [];
		const round = (value: number) => Math.round(value * 2) / 2;
		const items = Array.from(
			document.querySelectorAll<HTMLElement>(
				'article[data-rule], article[data-host], article[data-connection]'
			)
		);
		if (items.length < 2) out.push(`only ${items.length} items`);
		const seen = new Map<string, { edge: number; item: string }>();
		const check = (key: string, id: string, edge: number) => {
			const first = seen.get(key);
			if (!first) seen.set(key, { edge: round(edge), item: id });
			else if (Math.abs(first.edge - edge) > 0.5)
				out.push(`${id} ${key} ${round(edge)}, ${first.item} ${first.edge}`);
		};
		for (const item of items) {
			const id = item.dataset.rule ?? item.dataset.host ?? item.dataset.connection ?? '?';
			const cells: Record<string, HTMLElement | null> = {};
			for (const cell of ['identity', 'detail', 'summary', 'toggle']) {
				cells[cell] = item.querySelector<HTMLElement>(`[data-header-${cell}]`);
				if (!cells[cell]) {
					if (cell !== 'summary') out.push(`${id} lacks the ${cell} cell`);
					continue;
				}
				const box = cells[cell]!.getBoundingClientRect();
				check(`${cell} left`, id, box.left);
				check(`${cell} right`, id, box.right);
			}
			const client = item.querySelector('[data-client]');
			if (client) check('client left', id, client.getBoundingClientRect().left);
			const duration = item.querySelector('[data-duration]');
			const action = cells.summary?.querySelector('button');
			if (duration && cells.summary && cells.identity) {
				const box = duration.getBoundingClientRect();
				const summary = cells.summary.getBoundingClientRect();
				const identity = cells.identity.getBoundingClientRect();
				const ownRow = summary.top >= identity.bottom - 1 || identity.top >= summary.bottom - 1;
				check(ownRow ? 'duration left' : 'duration right', id, ownRow ? box.left : box.right);
			}
			if (action) {
				check('action left', id, action.getBoundingClientRect().left);
				check('action right', id, action.getBoundingClientRect().right);
			}
		}
		return out.slice(0, 8);
	});
	expect(report, name).toEqual([]);
}

// Labels squeezed to a character per line are neither clipped nor sticking out, so fitting is
// not enough: each matched label stays within its line budget, its text lines lie inside its own
// box and #main, and the three areas of a collapsed header (identity, detail, summary) never
// overlap.
export async function expectHeadersReadable(
	page: Page,
	name: string,
	maxLines: Record<string, number>
) {
	const problems = await page.evaluate((maxLines) => {
		const out: string[] = [];
		const main = document.getElementById('main')!.getBoundingClientRect();
		const lines = (element: Element) => {
			const style = getComputedStyle(element);
			const lineHeight = parseFloat(style.lineHeight) || parseFloat(style.fontSize) * 1.5;
			return Math.round(element.getBoundingClientRect().height / lineHeight);
		};
		for (const [selector, max] of Object.entries(maxLines)) {
			for (const element of document.querySelectorAll(selector)) {
				const box = element.getBoundingClientRect();
				if (box.width === 0) continue;
				const label = `${selector} "${element.textContent?.trim().slice(0, 40)}"`;
				if (lines(element) > max) out.push(`${label} ${lines(element)} lines > ${max}`);
				if (box.right > main.right + 1 || box.left < main.left - 1)
					out.push(`${label} outside main ${Math.round(box.left)}..${Math.round(box.right)}`);
				const range = document.createRange();
				range.selectNodeContents(element);
				const outside = Array.from(range.getClientRects()).find(
					(rect) => rect.width > 0 && (rect.right > box.right + 1 || rect.left < box.left - 1)
				);
				if (outside) out.push(`${label} text sticks out to ${Math.round(outside.right)}`);
			}
		}
		for (const article of document.querySelectorAll(
			'article[data-rule], article[data-host], article[data-connection]'
		)) {
			const areas = Array.from(article.firstElementChild!.children).map((area) =>
				area.getBoundingClientRect()
			);
			for (let first = 0; first < areas.length; first++) {
				for (let second = first + 1; second < areas.length; second++) {
					const [a, b] = [areas[first], areas[second]];
					if (
						a.left < b.right - 1 &&
						b.left < a.right - 1 &&
						a.top < b.bottom - 1 &&
						b.top < a.bottom - 1
					)
						out.push(`${article.getAttribute('aria-label')} areas ${first}/${second} overlap`);
				}
			}
		}
		return out.slice(0, 8);
	}, maxLines);
	expect(problems, name).toEqual([]);
}
