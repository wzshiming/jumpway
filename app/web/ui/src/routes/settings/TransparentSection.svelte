<script lang="ts">
	import { untrack } from 'svelte';
	import { configsApi } from '../../lib/api';
	import { t } from '../../lib/i18n.svelte';
	import type {
		CaptureAssign,
		CaptureEntry,
		CapturePart,
		CaptureRuleRole,
		CaptureShare
	} from '../../lib/types';
	import { createSectionForm } from './sectionForm.svelte';
	import SettingsForm from './SettingsForm.svelte';

	// The share of the traffic between the entries of the transparent proxy: a matrix of the parts of
	// the traffic and the entry that takes each, which presets fill in. It is written out as the mode
	// and the rules of the TUN and TPROXY sections below, as plain rules of their own, so that every
	// part is defined by rules one can read: the definition of each part, the rule of each entry that
	// decides it first, shows as the matrix changes. Rules edited by hand that no share writes out
	// are told so, and a share saved replaces them.
	interface Props {
		stored: CaptureShare | null;
		shown: boolean;
		dirty?: boolean;
		// Once the share is saved, for the TUN and TPROXY sections to take their rules again.
		onsaved?: () => void;
	}

	let { stored, shown, dirty = $bindable(false), onsaved }: Props = $props();

	const PARTS: CapturePart[] = ['tcp4', 'tcp6', 'udp4', 'udp6', 'dns'];
	const ENTRIES: CaptureEntry[] = ['tun', 'tproxy'];
	const PRESETS: { name: string; assign: CaptureAssign }[] = [
		{ name: 'tun', assign: { tcp4: 'tun', tcp6: 'tun', udp4: 'tun', udp6: 'tun', dns: '' } },
		{
			name: 'tproxy',
			assign: { tcp4: 'tproxy', tcp6: 'tproxy', udp4: 'tproxy', udp6: 'tproxy', dns: '' }
		},
		{
			name: 'auto',
			assign: { tcp4: 'tun', tcp6: 'tun', udp4: 'tun', udp6: 'tun', dns: '', backstop: true }
		}
	];

	// The TUN takes every part, so that TPROXY runs beside it only as its backstop.
	const allTUN = (a: CaptureAssign) =>
		PARTS.every((part) => (part === 'dns' && !a.dns) || a[part] === 'tun');
	const normal = ({ tcp4, tcp6, udp4, udp6, dns, backstop }: CaptureAssign): CaptureAssign => {
		const a: CaptureAssign = { tcp4, tcp6, udp4, udp6, dns: dns || '' };
		return backstop && allTUN(a) ? { ...a, backstop } : a;
	};
	const same = (a: CaptureAssign, b: CaptureAssign) =>
		JSON.stringify(normal(a)) === JSON.stringify(normal(b));
	const presetOf = (a: CaptureAssign) => PRESETS.find((p) => same(p.assign, a))?.name ?? null;

	// The share the config holds, or that of its mode for rules edited by hand.
	const initial = (): CaptureAssign =>
		normal(
			stored?.assign ?? PRESETS.find((p) => p.name === stored?.mode)?.assign ?? PRESETS[0].assign
		);

	const form = createSectionForm({
		section: 'transparent-proxy',
		draftFrom: () => untrack(initial),
		snapshot: (draft: CaptureAssign) => JSON.stringify(normal(draft)),
		read: (draft) => ({ ok: true, body: normal(draft) }),
		put: (assign) => configsApi.updateCaptureShare(assign),
		saved: () => onsaved?.(),
		ondirty: (value) => (dirty = value)
	});

	// What the draft is written out as: the stored share while unchanged, else a preview.
	let preview = $state<CaptureShare | null>(null);
	let previewError = $state<string | null>(null);
	$effect(() => {
		const draft = normal(form.draft);
		if (!form.dirty) {
			preview = null;
			previewError = null;
			return;
		}
		const controller = new AbortController();
		configsApi.previewCaptureShare(draft, controller.signal).then(
			(share) => {
				preview = share;
				previewError = null;
			},
			(error: unknown) => {
				if (!controller.signal.aborted) previewError = String(error);
			}
		);
		return () => controller.abort();
	});
	const shown_share = $derived(preview ?? stored);
	const handEdited = $derived(!form.dirty && stored !== null && stored.assign === null);

	// The rule of entry that decides part first, and what it does with it.
	function decision(entry: CaptureEntry, part: CapturePart) {
		const rules: CaptureRuleRole[] = shown_share?.[entry] ?? [];
		for (const role of rules) {
			const found = role.decides?.find((d) => d.part === part);
			if (found) return { rule: role.rule, action: found.action };
		}
		return null;
	}

	function pick(preset: CaptureAssign) {
		form.draft = { ...preset };
	}
</script>

<SettingsForm
	section="transparent-proxy"
	{shown}
	title={t('settingsSection.transparentProxy')}
	failure={form.failure}
	{dirty}
	saving={form.saving}
	onsave={() => void form.save()}
>
	<div class="flex flex-wrap items-center gap-2" role="group" aria-label={t('capturePreset')}>
		<span class="text-xs text-fg-muted">{t('capturePreset')}</span>
		{#each PRESETS as preset (preset.name)}
			<button
				type="button"
				class="btn btn-sm"
				aria-pressed={presetOf(form.draft) === preset.name}
				data-capture-preset={preset.name}
				onclick={() => pick(preset.assign)}
			>
				{t(`capturePreset.${preset.name}` as never)}
			</button>
		{/each}
		{#if !presetOf(form.draft)}
			<span class="text-xs text-fg-muted" data-capture-custom>{t('capturePreset.custom')}</span>
		{/if}
	</div>

	{#if handEdited}
		<p class="mt-3 text-xs text-warning" data-capture-hand-edited>{t('captureShareHandEdited')}</p>
	{/if}

	<div class="mt-3 overflow-x-auto">
		<table class="w-full text-sm" data-capture-matrix>
			<thead>
				<tr class="text-left text-xs text-fg-muted">
					<th class="py-1 pr-3 font-normal">{t('captureShare')}</th>
					{#each ENTRIES as entry (entry)}
						<th class="py-1 pr-3 font-normal">{t(`captureEntry.${entry}`)}</th>
					{/each}
				</tr>
			</thead>
			<tbody>
				{#each PARTS as part (part)}
					<tr class="border-t border-line align-top" data-capture-part={part}>
						<th scope="row" class="py-2 pr-3 text-left font-normal">
							{t(`captureCell.${part}`)}
							{#if part === 'dns'}
								<label class="mt-1 flex items-center gap-1 text-xs text-fg-muted">
									<input
										type="radio"
										name="capture-dns"
										value=""
										checked={!form.draft.dns}
										onchange={() => (form.draft.dns = '')}
										data-capture-choice="dns:"
									/>
									{t('captureEntry.follow')}
								</label>
							{/if}
						</th>
						{#each ENTRIES as entry (entry)}
							{@const owner =
								part === 'dns'
									? form.draft.dns || null
									: form.draft[part as Exclude<CapturePart, 'dns'>]}
							{@const decided = decision(entry, part)}
							<td class="py-2 pr-3">
								<label class="flex items-center gap-1.5">
									<input
										type="radio"
										name={`capture-${part}`}
										value={entry}
										checked={owner === entry}
										onchange={() => (form.draft[part] = entry)}
										data-capture-choice={`${part}:${entry}`}
									/>
									<span class="sr-only"
										>{t(`captureCell.${part}`)} {t(`captureEntry.${entry}`)}</span
									>
								</label>
								{#if decided}
									<code
										class="mt-1 block text-xs {decided.action === 'capture'
											? 'text-fg'
											: 'text-fg-muted'}"
										data-capture-definition={`${part}:${entry}`}
										>{decided.rule} · {t(`captureAction.${decided.action}`)}</code
									>
								{/if}
							</td>
						{/each}
					</tr>
				{/each}
			</tbody>
		</table>
	</div>

	{#if allTUN(form.draft)}
		<label class="mt-3 flex items-start gap-2 text-sm">
			<input
				type="checkbox"
				class="mt-0.5"
				checked={!!form.draft.backstop}
				onchange={(event) => (form.draft.backstop = event.currentTarget.checked)}
				aria-describedby="capture-backstop-help"
				data-capture-backstop
			/>
			<span>
				{t('captureBackstop')}
				<span id="capture-backstop-help" class="block text-xs text-fg-muted"
					>{t('captureBackstopHelp')}</span
				>
			</span>
		</label>
	{/if}

	{#if previewError}
		<p class="mt-2 text-xs text-danger">{previewError}</p>
	{/if}
	{#if shown_share}
		<p class="mt-3 text-xs text-fg-muted" data-capture-runs>
			{t(`capturePreset.${shown_share.mode}` as never)} ·
			{shown_share.defaults ? t('captureShareDefaults') : t('captureShareWritten')}
		</p>
		<div class="mt-2 grid gap-3 sm:grid-cols-2">
			{#each ENTRIES as entry (entry)}
				{#if shown_share[entry].length}
					<div data-capture-rules={entry}>
						<div class="text-xs text-fg-muted">{t(`captureEntry.${entry}`)}</div>
						<ol class="mt-1 space-y-0.5 text-xs">
							{#each shown_share[entry] as role, index (index)}
								<li class="flex flex-wrap items-baseline gap-1">
									<code>{role.rule}</code>
									{#if role.source}
										<span class="text-fg-subtle">({role.source})</span>
									{/if}
									{#each role.decides ?? [] as d (d.part)}
										<span class="rounded bg-surface-2 px-1 text-fg-muted"
											>{t(`captureCell.${d.part}`)}</span
										>
									{/each}
								</li>
							{/each}
						</ol>
					</div>
				{/if}
			{/each}
		</div>
	{/if}
</SettingsForm>
