<script lang="ts">
	import { tick } from 'svelte';
	import IconArrowDown from '~icons/lucide/arrow-down';
	import IconArrowUp from '~icons/lucide/arrow-up';
	import IconPlus from '~icons/lucide/plus';
	import IconTrash from '~icons/lucide/trash-2';
	import { t, type MessageKey } from '../../i18n.svelte';
	import { hopTitle, type HopRoles } from '../../rule';
	import { newHop, type DraftErrors, type HopDraft } from '../../ruleEditor';
	import Button from '../ui/Button.svelte';
	import IconButton from '../ui/IconButton.svelte';
	import HopCard from './HopCard.svelte';

	// The hops of a way that does not fork, a card each in the order they are written: hop 1 first.
	interface Props {
		hops: HopDraft[];
		// Per-URL errors are read from `urls`, keyed by UrlDraft.id, and cleared as the row is edited.
		errors: DraftErrors;
		idPrefix: string;
		roles: HopRoles;
		hint: MessageKey;
		// Opens the URL builder for the current text; resolves with the chosen URL or null.
		build: (current: string) => Promise<string | null>;
	}

	let { hops = $bindable(), errors = $bindable(), idPrefix, roles, hint, build }: Props = $props();

	const hintId = $derived(idPrefix + '-hint');
	const addHopId = $derived(idPrefix + '-add-hop');
	const hopId = (hop: HopDraft) => `${idPrefix}-hop-${hop.id}`;

	async function focus(id: string) {
		await tick();
		document.getElementById(id)?.focus();
	}

	function addHop() {
		const hop = newHop();
		hops.push(hop);
		void focus(`${idPrefix}-url-${hop.urls[0].id}`);
	}

	function removeHop(index: number) {
		hops.splice(index, 1);
		void focus(addHopId);
	}

	function move(index: number, offset: -1 | 1) {
		const target = index + offset;
		const hop = hops[index];
		[hops[index], hops[target]] = [hops[target], hops[index]];
		const again = offset < 0 ? target > 0 : target < hops.length - 1;
		void focus(`${hopId(hop)}-${offset < 0 === again ? 'up' : 'down'}`);
	}
</script>

<div class="space-y-3">
	<!-- Shown by the section's question mark; kept here to describe the list. -->
	<p id={hintId} class="sr-only">{t(hint)}</p>
	{#if hops.length}
		<ol class="space-y-3" aria-describedby={hintId}>
			{#each hops as hop, index (hop.id)}
				<li
					id={hopId(hop)}
					class="rounded-lg border border-line bg-surface p-3"
					aria-labelledby="{hopId(hop)}-title"
				>
					<HopCard
						bind:hop={hops[index]}
						bind:errors
						{idPrefix}
						title={hopTitle(index, hops.length, roles)}
						{build}
					>
						{#snippet actions()}
							<IconButton
								id="{hopId(hop)}-up"
								label={t('up')}
								disabled={index === 0}
								onclick={() => move(index, -1)}
							>
								<IconArrowUp class="size-4" aria-hidden="true" />
							</IconButton>
							<IconButton
								id="{hopId(hop)}-down"
								label={t('down')}
								disabled={index === hops.length - 1}
								onclick={() => move(index, 1)}
							>
								<IconArrowDown class="size-4" aria-hidden="true" />
							</IconButton>
							<IconButton label={t('deleteHop')} onclick={() => removeHop(index)}>
								<IconTrash class="size-4" aria-hidden="true" />
							</IconButton>
						{/snippet}
					</HopCard>
				</li>
			{/each}
		</ol>
	{/if}
	<Button id={addHopId} variant="secondary" onclick={addHop}>
		<IconPlus class="size-4" aria-hidden="true" />
		{t('addHop')}
	</Button>
</div>
