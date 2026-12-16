import { flushSync } from 'svelte';
import { afterEach, expect, test, vi } from 'vitest';
import { router } from './router.svelte';
import { routeFor, type Route } from './routes';
import { guardUnsaved } from './unsavedGuard.svelte';

let cleanup: (() => void) | null = null;

afterEach(() => {
	cleanup?.();
	cleanup = null;
	vi.restoreAllMocks();
});

function mountGuard(stays?: (to: Route) => boolean) {
	let dirty = $state(false);
	cleanup = $effect.root(() => guardUnsaved(() => dirty, stays));
	flushSync();
	return {
		set: (value: boolean) => {
			dirty = value;
			flushSync();
		}
	};
}

const unload = () => {
	const event = new Event('beforeunload', { cancelable: true });
	window.dispatchEvent(event);
	return event.defaultPrevented;
};

test('the browser asks before unloading only while there are unsaved edits', () => {
	const guard = mountGuard();
	expect(unload()).toBe(false);
	guard.set(true);
	expect(unload()).toBe(true);
	guard.set(false);
	expect(unload()).toBe(false);
	guard.set(true);
	cleanup?.();
	cleanup = null;
	expect(unload()).toBe(false);
});

test('registers a router leave guard for the component lifetime', () => {
	const unregister = vi.fn();
	const register = vi.spyOn(router, 'registerLeaveGuard').mockReturnValue(unregister);
	const guard = mountGuard();
	expect(register).toHaveBeenCalledOnce();
	const isDirty = register.mock.calls[0][0];
	expect(isDirty({} as never)).toBe(false);
	guard.set(true);
	expect(isDirty({} as never)).toBe(true);
	expect(register).toHaveBeenCalledOnce();
	cleanup?.();
	cleanup = null;
	expect(unregister).toHaveBeenCalledOnce();
});

test('navigation to a route it stays on is no leave, however dirty', () => {
	const register = vi.spyOn(router, 'registerLeaveGuard').mockReturnValue(() => {});
	const guard = mountGuard((to) => to.kind === 'settings');
	const isDirty = register.mock.calls[0][0];
	guard.set(true);
	expect(isDirty(routeFor('#/settings/dns'))).toBe(false);
	expect(isDirty(routeFor('#/yaml'))).toBe(true);
	guard.set(false);
	expect(isDirty(routeFor('#/yaml'))).toBe(false);
});
