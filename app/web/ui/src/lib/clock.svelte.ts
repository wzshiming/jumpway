import { createSubscriber } from 'svelte/reactivity';

// The current time, read reactively: an effect or derived that calls now() re-runs every second
// while it is alive. One timer serves every reader and stops with the last one.
const subscribe = createSubscriber((update) => {
	const timer = setInterval(update, 1000);
	return () => clearInterval(timer);
});

export function now(): number {
	subscribe();
	return Date.now();
}
