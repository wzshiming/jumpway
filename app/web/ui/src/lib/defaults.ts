// The Settings page fills every unset field with the value it stands for, from GET /defaults.
// A field differing from its default can be reset, and only those are saved: a field left at its
// default stays unset in config.yaml, so a later JumpWay with other defaults applies its own.

export type Changed<D> = { [K in keyof D]: boolean };

// normal and base are the normalised values of a draft and of the defaults' draft, key by key.
export function changedFields<D extends object>(
	normal: { [K in keyof D]: unknown },
	base: { [K in keyof D]: unknown }
): Changed<D> {
	const changed = {} as Changed<D>;
	for (const key of Object.keys(normal) as (keyof D)[]) {
		changed[key] = JSON.stringify(normal[key]) !== JSON.stringify(base[key]);
	}
	return changed;
}
