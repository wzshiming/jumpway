<script lang="ts">
	import IconX from '~icons/lucide/x';
	import {
		closeInspector,
		dismissInspector,
		INSPECT_ID,
		inspector
	} from '../../actions/inspect.svelte';
	import { hashLinks } from '../../actions/links';
	import { placeBelow, showInTopLayer, tabStops, type Placement } from '../../dom';
	import { t } from '../../i18n.svelte';
	import AddressDetails from './AddressDetails.svelte';
	import ChannelDetails from './ChannelDetails.svelte';
	import ConnectionPath from './ConnectionPath.svelte';
	import ProcessDetails from './ProcessDetails.svelte';
	import ProxyDetails from './ProxyDetails.svelte';
	import RuleDetails from './RuleDetails.svelte';

	// The one detail card: what an address, rule or process is, anchored below its trigger.
	let element = $state<HTMLElement | null>(null);
	let at = $state<Placement>({ left: 0, top: 0 });
	let shown: HTMLElement | null = null;

	const subject = $derived(inspector.subject);
	const label = $derived.by(() => {
		if (!subject) return '';
		switch (subject.kind) {
			case 'address':
				return t('inspect.label', { value: subject.value });
			case 'rule':
				return t('inspect.label', { value: subject.name });
			case 'proxy':
				return t('inspect.label', { value: subject.title });
			case 'path':
				return t('inspect.label', { value: t('path') });
			case 'channel':
				return t('inspect.label', { value: 'virtual://' + subject.name });
			default:
				return t('inspect.label', { value: `${subject.name} (${subject.pid})` });
		}
	});

	$effect(() => {
		const anchor = inspector.anchor;
		const card = element;
		if (!anchor || !card || !subject) return;
		if (shown !== card) {
			// When the top layer is busy it still renders in place.
			showInTopLayer(card);
			shown = card;
		}
		position(anchor, card);
		// The content can change size as answers arrive.
		const observer =
			typeof ResizeObserver === 'function'
				? new ResizeObserver(() => position(anchor, card))
				: null;
		observer?.observe(card);
		// A poll can move the trigger (a list re-sorts): the card follows it.
		let frame = 0;
		let last = '';
		const follow = () => {
			const { top, left, bottom } = anchor.getBoundingClientRect();
			const where = `${top},${left},${bottom}`;
			if (where !== last) {
				if (last) position(anchor, card);
				last = where;
			}
			frame = requestAnimationFrame(follow);
		};
		if (typeof requestAnimationFrame === 'function') frame = requestAnimationFrame(follow);
		return () => {
			observer?.disconnect();
			cancelAnimationFrame(frame);
		};
	});

	function position(anchor: HTMLElement, card: HTMLElement) {
		at = placeBelow(anchor, card, 'start');
	}

	$effect(() => {
		if (!subject) return;
		const keydown = (event: KeyboardEvent) => {
			if (event.key === 'Escape') dismissInspector(element);
		};
		const pointerdown = (event: PointerEvent) => {
			const target = event.target as Node;
			if (element?.contains(target) || inspector.anchor?.contains(target)) return;
			closeInspector();
		};
		// A pinned card follows its trigger; a hover card goes away.
		const scroll = (event: Event) => {
			if (element?.contains(event.target as Node)) return;
			const anchor = inspector.anchor;
			if (!inspector.pinned || !anchor || !element) closeInspector();
			else position(anchor, element);
		};
		const resize = () => {
			if (inspector.anchor && element) position(inspector.anchor, element);
		};
		document.addEventListener('keydown', keydown);
		document.addEventListener('pointerdown', pointerdown, true);
		document.addEventListener('scroll', scroll, { capture: true, passive: true });
		window.addEventListener('resize', resize);
		return () => {
			document.removeEventListener('keydown', keydown);
			document.removeEventListener('pointerdown', pointerdown, true);
			document.removeEventListener('scroll', scroll, { capture: true });
			window.removeEventListener('resize', resize);
		};
	});

	// A pinned card takes focus, so the keyboard reaches its links; it is placed after the whole
	// page, so Tab would not get there from its trigger.
	$effect(() => {
		if (inspector.pinned && inspector.anchor && element) element.focus({ preventScroll: true });
	});

	// Tab out of either end of the card goes back to the trigger, so the keyboard carries on from
	// there: Shift+Tab stops on it, Tab moves on past it.
	function onkeydown(event: KeyboardEvent) {
		if (event.key !== 'Tab' || !element) return;
		const stops = tabStops(element);
		const at = document.activeElement;
		const edge = event.shiftKey ? at === element || at === stops[0] : at === stops.at(-1);
		if (!edge && stops.length > 0) return;
		if (event.shiftKey) event.preventDefault();
		dismissInspector(element);
	}

	// Focus moving on to the page closes the card, as a click there does.
	function onfocusout(event: FocusEvent) {
		const next = event.relatedTarget;
		if (!(next instanceof Node) || element?.contains(next)) return;
		if (inspector.anchor?.contains(next)) return;
		closeInspector();
	}

	// A closing card leaves the top layer before it is removed.
	$effect(() => {
		if (!subject) shown = null;
	});
</script>

{#if subject}
	<div
		bind:this={element}
		id={INSPECT_ID}
		role="dialog"
		tabindex="-1"
		aria-label={label}
		popover="manual"
		class="fixed inset-auto z-50 m-0 w-[min(340px,calc(100vw-16px))] overflow-visible rounded-lg border border-line bg-surface p-3 text-left text-[13px] text-fg shadow-lg"
		style:left="{at.left}px"
		style:top="{at.top}px"
		data-inspect={subject.kind}
		use:hashLinks
		onpointerenter={inspector.hold}
		onpointerleave={inspector.release}
		{onkeydown}
		{onfocusout}
	>
		{#if inspector.pinned}
			<button
				type="button"
				class="icon-btn absolute top-2 right-2 size-6"
				aria-label={t('inspect.close')}
				onclick={() => dismissInspector(element)}
			>
				<IconX class="size-3.5" aria-hidden="true" />
			</button>
		{/if}
		{#key subject}
			{#if subject.kind === 'address'}
				<AddressDetails value={subject.value} />
			{:else if subject.kind === 'rule'}
				<RuleDetails name={subject.name} />
			{:else if subject.kind === 'proxy'}
				<ProxyDetails title={subject.title} urls={subject.urls} />
			{:else if subject.kind === 'path'}
				<header class="pr-7">
					<p class="text-xs text-fg-subtle">{t('path')}</p>
				</header>
				<div class="mt-2" data-inspect-path>
					<ConnectionPath path={subject.path} target={subject.target} interactive={false} />
				</div>
			{:else if subject.kind === 'channel'}
				<ChannelDetails name={subject.name} />
			{:else}
				<ProcessDetails pid={subject.pid} name={subject.name} />
			{/if}
		{/key}
	</div>
{/if}
