// localStorage access that never throws: storage may be denied (private mode, disabled cookies),
// in which case reads come back empty and writes are dropped, while the in-memory choice still applies.

export function readStorage(key: string): string | null {
	try {
		return localStorage.getItem(key);
	} catch {
		return null;
	}
}

export function writeStorage(key: string, value: string): void {
	try {
		localStorage.setItem(key, value);
	} catch {
		// Denied storage only loses the choice across reloads.
	}
}
