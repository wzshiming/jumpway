import { text } from './format';

// Readers of the text fields the settings forms share, and the rule editor's idle and host:port.

// A port as the settings take it: whole decimal digits from 0 to 65535. The rule editor reads its
// own ports more loosely.
export function parsePort(value: string): number | null {
	const trimmed = value.trim();
	if (!/^\d{1,5}$/.test(trimmed)) return null;
	const port = Number(trimmed);
	return port > 65535 ? null : port;
}

export const readLines = (value: string): string[] =>
	value
		.split(/\r?\n/)
		.map((line) => line.trim())
		.filter(Boolean);

// 0 means the default, so it drafts as the empty field.
export const idleText = (idle: number | undefined): string => (idle ? text(idle) : '');

// Whole seconds, stored as a uint32; empty is 0, the default.
export function parseIdle(value: string): number | null {
	const trimmed = value.trim();
	if (!trimmed) return 0;
	const idle = Number(trimmed);
	return /^\d+$/.test(trimmed) && idle <= 0xffffffff ? idle : null;
}

// Like net.SplitHostPort: an IPv6 host needs brackets; the host must be non-empty, the port 1 to 65535.
export function isHostPort(value: string): boolean {
	const match = /^(?:\[([^\]]*)\]|([^:[\]]*)):(\d+)$/.exec(value);
	if (!match) return false;
	const port = Number(match[3]);
	return !!(match[1] ?? match[2]) && port >= 1 && port <= 65535;
}
