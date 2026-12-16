// Pure helpers shared by the state, App and rule-editor tests. They hold no state of their own:
// each test file keeps its own `let` variables, stubs and setup hooks.
import { vi } from 'vitest';
import { ApiError } from '../lib/api';
import type { ProtocolDraft, RuleDraft } from '../lib/ruleEditor';
import type { Protocol } from '../lib/types';

// ---- Pollers and stores (lib/state-*.test.ts)

export function setVisibility(state: 'visible' | 'hidden') {
	Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state });
	document.dispatchEvent(new Event('visibilitychange'));
}

export type Pending<T> = {
	resolve: (value: T) => void;
	reject: (error: unknown) => void;
	signal: AbortSignal;
};

export function fakeLoader<T>() {
	const pending: Pending<T>[] = [];
	const load = vi.fn(
		(signal: AbortSignal) =>
			new Promise<T>((resolve, reject) => {
				pending.push({ resolve, reject, signal });
				signal.addEventListener('abort', () => reject(new ApiError('aborted', 'aborted', null)));
			})
	);
	return { load, pending };
}

export const tick = () => vi.advanceTimersByTimeAsync(0);

// ---- The mounted app (App-*.test.ts)

export const json = (body: unknown) =>
	new Response(JSON.stringify(body), {
		status: 200,
		headers: { 'Content-Type': 'application/json' }
	});

export const click = (element: Element) =>
	element.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }));

export const settle = () => vi.advanceTimersByTimeAsync(0);

// Below the desktop breakpoint: header + drawer instead of the sidebar.
export function stubMobile() {
	vi.stubGlobal(
		'matchMedia',
		vi.fn((query: string) => ({
			matches: false,
			media: query,
			addEventListener: vi.fn(),
			removeEventListener: vi.fn()
		}))
	);
}

// ---- The rule editor (lib/ruleEditor-*.test.ts)

export const urlsOf = (draft: RuleDraft, side: 'listen' | 'forward') =>
	draft[side].way.map((hop) => hop.urls.map((url) => url.value));

// What a legacy rule without protocols serves; readRule always spells it out.
export const LEGACY: Protocol[] = [
	{ type: 'http' },
	{ type: 'socks5' },
	{ type: 'socks4' },
	{ type: 'ssh' }
];
export const row = (draft: RuleDraft, type: string): ProtocolDraft =>
	draft.listen.protocols.find((entry) => entry.type === type)!;
