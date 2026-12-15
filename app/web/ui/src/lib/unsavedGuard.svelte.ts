import { untrack } from 'svelte';
import { router } from './router.svelte';

// Asks before unsaved edits are lost: the browser's own prompt on reload or close, and the router's
// confirmation on navigation inside the app. Call it while a component initialises; both guards
// go away with the component.
export function guardUnsaved(isDirty: () => boolean): void {
	$effect(() => untrack(() => router.registerLeaveGuard(() => isDirty())));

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
