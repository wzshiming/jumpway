<script lang="ts">
	import Skeleton from '../../lib/components/ui/Skeleton.svelte';
	import { t } from '../../lib/i18n.svelte';
</script>

<!-- The editor's first steps as placeholders, while the stored rule loads. -->
{#snippet fieldSkeleton(width = 'w-full')}
	<div class="min-w-0">
		<Skeleton class="mb-1.5 h-3 w-20" />
		<Skeleton class="h-8 rounded-md {width}" />
	</div>
{/snippet}

<div aria-busy="true">
	<span class="sr-only">{t('loading')}</span>
	<div class="band pt-0">
		<Skeleton class="mb-3 h-5 w-24" />
		<div class="grid items-end gap-4 sm:grid-cols-[minmax(0,1fr)_auto]">
			{@render fieldSkeleton()}
			<Skeleton class="my-1.5 h-5 w-20 rounded-full" />
		</div>
		<div class="mt-5 grid gap-3 sm:grid-cols-2">
			<Skeleton class="h-16 rounded-lg" />
			<Skeleton class="h-16 rounded-lg" />
		</div>
	</div>
	{#each [0, 1] as band (band)}
		<div class="band mt-5">
			<Skeleton class="mb-3 h-5 w-24" />
			<div class="grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
				{@render fieldSkeleton()}
				{@render fieldSkeleton()}
			</div>
		</div>
	{/each}
</div>
