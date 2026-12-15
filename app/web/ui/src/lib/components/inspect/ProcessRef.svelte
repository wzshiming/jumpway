<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import IconCpu from '~icons/lucide/cpu';
	import { inspect } from '../../actions/inspect.svelte';
	import { t } from '../../i18n.svelte';

	// A local process named outside its own item: its name, then a tag with its PID that opens the
	// process's card, as an address's tag does. Extra attributes go on the whole.
	interface Props extends HTMLAttributes<HTMLElement> {
		pid: number;
		name: string;
		// Classes of the name.
		class?: string;
	}

	let { pid, name, class: nameClass = '', ...rest }: Props = $props();
</script>

<!-- Inline flow: the tag follows the name's last word instead of taking a line of its own. -->
<span class="max-w-full min-w-0 [overflow-wrap:anywhere]" {...rest}>
	<span class={nameClass}>{name}</span>
	<button
		type="button"
		class="relative z-10 -my-0.5 ml-0.5 inline-flex cursor-help items-center gap-1 rounded-md bg-surface-2 px-1.5 py-0.5 align-middle font-sans text-xs leading-4 font-medium whitespace-nowrap text-fg-muted tabular-nums hover:bg-line"
		aria-label={t('inspect.label', { value: `${name} (${pid})` })}
		data-process-pid={pid}
		use:inspect={{ kind: 'process', pid, name }}
	>
		<IconCpu class="size-3" aria-hidden="true" />{pid}
	</button>
</span>
