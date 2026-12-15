<script lang="ts">
	import { tick } from 'svelte';
	import IconArrowDown from '~icons/lucide/arrow-down';
	import IconArrowUp from '~icons/lucide/arrow-up';
	import IconPlus from '~icons/lucide/plus';
	import IconX from '~icons/lucide/x';
	import { t, type MessageKey } from '../../i18n.svelte';
	import {
		addLayer,
		catalog,
		changeStack,
		fittingLayer,
		moveLayer,
		removeLayer,
		setLayer,
		stackOf,
		type BuilderValues,
		type ProxyLayout,
		type StackError,
		type StackOptions
	} from '../../urlBuilder';
	import Button from '../ui/Button.svelte';
	import Field from '../ui/Field.svelte';
	import IconButton from '../ui/IconButton.svelte';
	import UrlBuilderOption from './UrlBuilderOption.svelte';

	// The layers a proxy is carried over, outermost first, each with its options, then the network beneath them and
	// why the stack does not fit, when it does not. Focus follows the layer that was added, moved or removed.
	interface Props {
		layout: ProxyLayout;
		values: BuilderValues;
		expanded: Record<string, boolean>;
		// The proxy's entry and then one per layer, as stackOptions lists them.
		options: StackOptions[];
		stack: StackError | null;
		errorId: string;
	}

	let {
		layout,
		values = $bindable(),
		expanded = $bindable(),
		options,
		stack,
		errorId
	}: Props = $props();

	const layers = $derived(stackOf(values));
	const layerId = (index: number) => 'url-builder-layer-' + index;

	async function focus(id: string) {
		await tick();
		document.getElementById(id)?.focus();
	}

	function appendLayer() {
		const count = stackOf(values).length;
		values = addLayer(layout, values, fittingLayer(layout, values));
		void focus(layerId(count));
	}

	function dropLayer(index: number) {
		const count = stackOf(values).length;
		values = removeLayer(layout, values, index);
		void focus(count > 1 ? layerId(Math.min(index, count - 2)) : 'url-builder-add-layer');
	}

	function shiftLayer(index: number, offset: -1 | 1) {
		values = moveLayer(layout, values, index, offset);
		void focus(layerId(index + offset));
	}
</script>

{#each layers as layer, index (index)}
	<div class="flex items-end gap-1">
		<div class="min-w-0 flex-1">
			<Field id={layerId(index)} label={t('builderLayer', { number: index + 1 })}>
				{#snippet children()}
					<select
						id={layerId(index)}
						class="input"
						value={layer}
						onchange={(event) =>
							(values = setLayer(layout, values, index, event.currentTarget.value))}
					>
						{#each catalog.adapters as adapter (adapter.name)}
							<option value={adapter.name}>{t(`layer.${adapter.name}` as MessageKey)}</option>
						{/each}
					</select>
				{/snippet}
			</Field>
		</div>
		<IconButton label={t('up')} disabled={index === 0} onclick={() => shiftLayer(index, -1)}>
			<IconArrowUp class="size-4" aria-hidden="true" />
		</IconButton>
		<IconButton
			label={t('down')}
			disabled={index === layers.length - 1}
			onclick={() => shiftLayer(index, 1)}
		>
			<IconArrowDown class="size-4" aria-hidden="true" />
		</IconButton>
		<IconButton label={t('remove')} onclick={() => dropLayer(index)}>
			<IconX class="size-4" aria-hidden="true" />
		</IconButton>
	</div>
	<UrlBuilderOption {layout} entry={options[index + 1]} bind:values bind:expanded />
{/each}
<Button id="url-builder-add-layer" variant="ghost" onclick={appendLayer}>
	<IconPlus class="size-4" aria-hidden="true" />
	{t('builderAddLayer')}
</Button>
<Field id="url-builder-network" label={t('field.network')}>
	{#snippet children()}
		<select
			id="url-builder-network"
			class="input"
			value={values.network}
			onchange={(event) =>
				(values = changeStack(layout, values, {
					network: event.currentTarget.value
				}))}
		>
			<option value="">{t('network.auto')}</option>
			{#each catalog.networks as network (network.name)}
				<option value={network.name}>{t(`network.${network.name}` as MessageKey)}</option>
			{/each}
		</select>
	{/snippet}
</Field>
{#if stack}
	<p id={errorId} class="text-xs text-danger">
		{t('builderStackError', {
			layer: stack.layer,
			plane: t(`plane.${stack.plane}`)
		})}
	</p>
{/if}
