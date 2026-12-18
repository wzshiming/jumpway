<script lang="ts">
	import Field from '../../lib/components/ui/Field.svelte';
	import type { FuseDraft } from '../../lib/captureSettings';
	import { t } from '../../lib/i18n.svelte';

	// The fuse of the TUN or TPROXY entry: what the entry does while it is on but not up, a
	// checkbox per behavior, each off unless checked.
	interface Props {
		// The group's id; each behavior's checkbox is `${id}-${behavior}`.
		id: string;
		help: string;
		fuse: FuseDraft;
		changed: boolean;
		onreset: () => void;
	}

	let { id, help, fuse = $bindable(), changed, onreset }: Props = $props();
</script>

<Field {id} group {changed} {onreset} label={t('fuse')} {help}>
	{#snippet children()}
		<div class="flex min-h-8 flex-wrap items-center gap-x-5 gap-y-2">
			<label class="inline-flex h-8 items-center gap-2 text-sm">
				<input
					id="{id}-block"
					type="checkbox"
					class="size-4 accent-accent"
					bind:checked={fuse.block}
				/>
				{t('fuse.block')}
			</label>
		</div>
	{/snippet}
</Field>
