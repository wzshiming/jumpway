import { flushSync, mount, unmount } from 'svelte';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { ApiError } from '../../api';
import { i18n } from '../../i18n.svelte';
import ErrorBanner from './ErrorBanner.svelte';

let app: ReturnType<typeof mount> | null = null;

beforeEach(() => i18n.init());
afterEach(() => {
	if (app) unmount(app);
	app = null;
	document.body.innerHTML = '';
});

test('shows the error and retries on click', () => {
	const target = document.body.appendChild(document.createElement('div'));
	const onretry = vi.fn();
	app = mount(ErrorBanner, {
		target,
		props: { error: new ApiError('network', 'down', null), onretry }
	});
	flushSync();
	const banner = target.querySelector('[role="alert"]')!;
	expect(banner.textContent).toContain('Cannot reach JumpWay');
	const retry = banner.querySelector('button')!;
	expect(retry.textContent?.trim()).toBe('Retry');
	retry.click();
	expect(onretry).toHaveBeenCalledOnce();
});
