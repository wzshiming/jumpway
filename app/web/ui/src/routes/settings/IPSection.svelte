<script lang="ts">
	import { untrack } from 'svelte';
	import { busy } from '../../lib/busy.svelte';
	import Field from '../../lib/components/ui/Field.svelte';
	import { t } from '../../lib/i18n.svelte';
	import { configsApi } from '../../lib/api';
	import { ipChanged, ipDraftFrom, ipSnapshot, readIP, type IPDraft } from '../../lib/ipSettings';
	import type { WriteFailure } from '../../lib/settings';
	import type { IP } from '../../lib/types';
	import { writeSection } from './save';
	import SettingsForm from './SettingsForm.svelte';

	// The IP families JumpWay uses; UDP, DNS, TUN and TPROXY follow the saved choice.
	interface Props {
		stored: IP;
		defaults: IP;
		shown: boolean;
		dirty?: boolean;
		// The family the saved settings keep, '' for both; updated on every save.
		family?: IPDraft['family'];
	}

	let {
		stored,
		defaults,
		shown,
		dirty = $bindable(false),
		family = $bindable('')
	}: Props = $props();

	let ip = $state<IPDraft>(untrack(() => ipDraftFrom(stored, defaults)));
	let baseline = $state(untrack(() => ipSnapshot(ip)));
	let saving = $state(false);
	let failure = $state<WriteFailure | null>(null);
	const mods = $derived(ipChanged(ip, defaults));

	$effect.pre(() => {
		dirty = ipSnapshot(ip) !== baseline;
		family = (JSON.parse(baseline) as IPDraft).family;
	});

	async function save() {
		if (busy.value) return;
		await writeSection(
			() => configsApi.updateIP(readIP(ip, defaults)),
			(value) => (saving = value),
			(value) => (failure = value),
			() => (baseline = ipSnapshot(ip))
		);
	}
</script>

<SettingsForm
	section="ip"
	{shown}
	title={t('ip')}
	help={t('ipIntro')}
	{failure}
	{dirty}
	{saving}
	onsave={() => void save()}
>
	<div class="grid items-start gap-4 sm:grid-cols-2">
		<Field
			id="ip-family"
			changed={mods.family}
			onreset={() => (ip = { ...ip, family: ipDraftFrom(null, defaults).family })}
			label={t('ipFamily')}
			help={t('ipFamilyHelp')}
		>
			{#snippet children({ describedBy })}
				<select id="ip-family" class="input" bind:value={ip.family} aria-describedby={describedBy}>
					<option value="">{t('ipFamily.both')}</option>
					<option value="ipv4">{t('ipFamily.ipv4')}</option>
					<option value="ipv6">{t('ipFamily.ipv6')}</option>
				</select>
			{/snippet}
		</Field>
	</div>
</SettingsForm>
