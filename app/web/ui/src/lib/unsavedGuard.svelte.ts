import { untrack } from 'svelte';
import { router } from './router.svelte';
import type { Route } from './routes';

// Asks before unsaved edits are lost: the browser's own prompt on reload or close, and the router's
// confirmation on navigation inside the app. A route `stays` accepts is no leave, so its navigation
// keeps the edits without asking. Call it while a component initialises; both guards go away with
// the component.
export function guardUnsaved(isDirty: () => boolean, stays?: (to: Route) => boolean): void {
	$effect(() => untrack(() => router.registerLeaveGuard((to) => !stays?.(to) && isDirty())));

	$effect(() => {
		if (!isDirty()) return;
		const warn = (event: BeforeUnloadEvent) => {
			event.preventDefault();
			event.returnValue = '';
		};
		window.addEventListener('beforeunload', warn);
		return () => window.removeEventListener('beforeunload', warn);
	});
}
