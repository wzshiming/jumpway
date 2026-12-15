<script lang="ts">
	import Skeleton from '../../lib/components/ui/Skeleton.svelte';
</script>

<!-- A rule card as a placeholder, while the rules load. -->
<div class="flex flex-col gap-3 rounded-lg border border-line bg-surface p-4" data-skeleton-card>
	<!-- Bars one line (1lh) of the type they stand in for, so a card lands exactly where its placeholder was. -->
	<div class="flex items-start justify-between gap-3">
		<div class="min-w-0 flex-1">
			<Skeleton class="h-[1lh] w-2/5 text-[15px]" />
			<Skeleton class="mt-0.5 h-[1lh] w-1/4 text-xs" />
		</div>
		<div class="flex shrink-0 items-center gap-2">
			<Skeleton class="h-5 w-16 rounded-full" />
			<Skeleton class="h-5 w-9 rounded-full" />
		</div>
	</div>
	<!-- A local entry, an exit chain with one row of hops and a target: rails, captions and values one line (1lh) of the type they stand in for. -->
	<div class="grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-2.5 text-sm">
		<Skeleton class="size-6 rounded-full" />
		<div class="pb-2">
			<Skeleton class="h-[1lh] w-2/5 text-xs" />
			<Skeleton class="h-[1lh] w-3/5 text-[13px]" />
		</div>
		<span></span>
		<div class="pb-2 text-xs">
			<Skeleton class="h-[1lh] w-1/3" />
			<Skeleton class="mt-1 h-[calc(1lh+4px)] w-1/2 rounded text-[12px]" />
		</div>
		<Skeleton class="size-6 rounded-full" />
		<div>
			<Skeleton class="h-[1lh] w-1/2 text-xs" />
			<Skeleton class="h-[1lh] w-2/5 text-[13px]" />
		</div>
	</div>
	<!-- Sized like the stacked rates with their line and the icon actions so the footer wraps where a card's does. -->
	<div
		class="mt-auto flex flex-wrap items-center justify-between gap-x-3 gap-y-1 border-t border-line pt-3"
	>
		<div class="flex items-center gap-2 text-[13px]">
			<div class="flex flex-col gap-y-0.5">
				{#each { length: 2 } as _, line (line)}
					<span class="inline-flex items-center gap-1">
						<Skeleton class="size-3 rounded-sm" />
						<Skeleton class="h-[1lh] w-[11ch] font-mono" />
					</span>
				{/each}
			</div>
			<Skeleton class="h-9 w-16" />
		</div>
		<span class="-my-1.5 ml-auto flex h-8 items-center">
			<Skeleton class="h-4 w-[8.5rem]" />
		</span>
	</div>
</div>
