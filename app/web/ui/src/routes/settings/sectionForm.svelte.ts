import { untrack } from 'svelte';
import { busy } from '../../lib/busy.svelte';
import type { SettingsSection } from '../../lib/routes';
import type { WriteFailure } from '../../lib/write';
import { focusInvalid, writeSection } from './save';

// What a draft reads as: the body the server takes, or the errors of the fields that do not read.
export type SectionRead<B, E> = { ok: true; body: B } | { ok: false; errors: E };

// What a write reports to its form: whether it runs, why it was refused, and that the draft is
// saved, which makes it the baseline.
export interface SectionWrite {
	setSaving: (saving: boolean) => void;
	setFailure: (failure: WriteFailure | null) => void;
	rebaseline: () => void;
}

interface CommonOptions<D, B, E> {
	section: SettingsSection;
	// The draft the form starts from, read once.
	draftFrom: () => D;
	// The draft as it would be saved: the form is dirty while it differs from the saved one's.
	snapshot: (draft: D) => string;
	read: (draft: D) => SectionRead<B, E>;
	// Told whether the draft holds unsaved edits, before the DOM updates.
	ondirty: (dirty: boolean) => void;
	// Once a write is saved, applied or not, before the saved draft becomes the baseline.
	saved?: (body: B, draft: D) => void;
}

// A section saves its body with put, through writeSection, or writes it its own way.
export type SectionFormOptions<D, B, E> = CommonOptions<D, B, E> &
	(
		| { put: (body: B) => Promise<unknown> }
		| { write: (body: B, form: SectionWrite) => Promise<void> }
	);

export interface SectionForm<D, B, E extends object> {
	draft: D;
	errors: E;
	readonly saving: boolean;
	readonly failure: WriteFailure | null;
	// The snapshot of the draft last saved, or loaded.
	readonly baseline: string;
	readonly dirty: boolean;
	// The form element, for focusing the field a save marks invalid.
	element: HTMLFormElement | null;
	// Puts one field's value back and clears the errors of the form.
	reset<K extends keyof D>(key: K, value: D[K]): void;
	// Applies change to the draft and to the draft last saved alike, as when the server changed what was saved, so
	// that the form shows it without taking it for an edit.
	follow(change: (draft: D) => void): void;
	// The draft as the server takes it, or null with its errors marked and the first focused.
	read(): B | null;
	save(): Promise<void>;
}

// One settings section's form: its draft, the saved baseline it is compared with, the errors
// a save marks, and the save itself. Created while the section's component initialises.
export function createSectionForm<D extends object, B, E extends object = Record<never, never>>(
	options: SectionFormOptions<D, B, E>
): SectionForm<D, B, E> {
	const { section, snapshot } = options;
	let draft = $state<D>(untrack(options.draftFrom));
	// The draft last saved, or loaded, which the baseline is the snapshot of.
	let saved = untrack(() => $state.snapshot(draft)) as D;
	let baseline = $state(untrack(() => snapshot(draft)));
	let errors = $state<E>({} as E);
	let saving = $state(false);
	let failure = $state<WriteFailure | null>(null);
	let element = $state<HTMLFormElement | null>(null);
	const dirty = $derived(snapshot(draft) !== baseline);

	$effect.pre(() => {
		options.ondirty(dirty);
	});

	// The body, or the errors marked and the focus of the first invalid field under way.
	function check(): { body: B } | { focused: Promise<void> } {
		const result = options.read(draft);
		if (result.ok) return { body: result.body };
		errors = result.errors;
		return { focused: focusInvalid(section, element) };
	}

	function read(): B | null {
		const checked = check();
		if ('body' in checked) return checked.body;
		void checked.focused;
		return null;
	}

	return {
		get draft() {
			return draft;
		},
		set draft(value) {
			draft = value;
		},
		get errors() {
			return errors;
		},
		set errors(value) {
			errors = value;
		},
		get saving() {
			return saving;
		},
		get failure() {
			return failure;
		},
		get baseline() {
			return baseline;
		},
		get dirty() {
			return dirty;
		},
		get element() {
			return element;
		},
		set element(value) {
			element = value;
		},
		reset(key, value) {
			draft = { ...draft, [key]: value };
			errors = {} as E;
		},
		follow(change) {
			change(draft);
			change(saved);
			baseline = snapshot(saved);
		},
		read,
		async save() {
			if (busy.value) return;
			const checked = check();
			if (!('body' in checked)) {
				await checked.focused;
				return;
			}
			const { body } = checked;
			const form: SectionWrite = {
				setSaving: (value) => (saving = value),
				setFailure: (value) => (failure = value),
				rebaseline: () => {
					options.saved?.(body, draft);
					saved = $state.snapshot(draft) as D;
					baseline = snapshot(draft);
				}
			};
			if ('write' in options) {
				await options.write(body, form);
				return;
			}
			const { put } = options;
			await writeSection(() => put(body), form.setSaving, form.setFailure, form.rebaseline);
		}
	};
}
