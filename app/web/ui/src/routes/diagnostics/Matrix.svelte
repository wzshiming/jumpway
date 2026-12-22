<script lang="ts" module>
	// A comparison of targets, one a row, by columns: the regions by the providers.
	export interface MatrixRow {
		key: string;
		label: string;
		detail: string;
	}
</script>

<script lang="ts" generics="Row extends MatrixRow, Col extends { key: string }">
	import type { Snippet } from 'svelte';

	interface Props {
		// What the rows are, over their column.
		corner: string;
		rows: readonly Row[];
		columns: readonly Col[];
		// What names a column.
		head: Snippet<[Col]>;
		// What a column sums up, under its name.
		note: (column: Col) => string;
		cell: Snippet<[Row, Col]>;
	}

	let { corner, rows, columns, head, note, cell }: Props = $props();
</script>

<div class="overflow-x-auto rounded-md border border-line bg-surface">
	<table class="w-full min-w-max text-sm" data-matrix>
		<thead>
			<tr class="border-b border-line text-left">
				<th scope="col" class="px-4 py-2.5 text-xs font-medium text-fg-muted">{corner}</th>
				{#each columns as column (column.key)}
					<th scope="col" class="px-4 py-2.5 align-top" data-matrix-column={column.key}>
						{@render head(column)}
						<p class="text-xs font-normal text-fg-muted tabular-nums" data-matrix-note>
							{note(column)}
						</p>
					</th>
				{/each}
			</tr>
		</thead>
		<tbody class="divide-y divide-line">
			{#each rows as row (row.key)}
				<tr data-matrix-row={row.key}>
					<th scope="row" class="px-4 py-2 text-left font-normal">
						<div class="min-w-0">
							<p class="font-semibold text-fg">{row.label}</p>
							<p class="max-w-[18rem] truncate text-xs text-fg-subtle">
								{row.detail}
							</p>
						</div>
					</th>
					{#each columns as column (column.key)}
						<td class="px-4 py-2">{@render cell(row, column)}</td>
					{/each}
				</tr>
			{/each}
		</tbody>
	</table>
</div>
