<script lang="ts">
	import { t, type MessageKey } from '../../i18n.svelte';
	import type { ProcessRule, TPROXYExplanation, TPROXYRule } from '../../types';
	import { tproxyRows, tproxySets, type TPROXYRow } from '../../explainRules';
	import MatchValue from '../inspect/MatchValue.svelte';
	import RuleRef from '../inspect/RuleRef.svelte';
	import NetworkBadge from '../stats/NetworkBadge.svelte';
	import HelpTip from './HelpTip.svelte';
	import RuleConditions from './RuleConditions.svelte';

	interface Props {
		explanation: TPROXYExplanation;
	}

	let { explanation }: Props = $props();

	const SYSTEM_ACTIONS: Record<TPROXYRule['action'], { label: MessageKey; tone: string }> = {
		capture: { label: 'explainAction.redirect', tone: 'bg-accent-soft text-accent' },
		pass: { label: 'explainAction.pass', tone: 'bg-surface-2 text-fg-muted' },
		reject: { label: 'explainAction.reject', tone: 'bg-danger-soft text-danger' }
	};
	const PROCESS_ACTIONS: Record<ProcessRule['action'], { label: MessageKey; tone: string }> = {
		capture: { label: 'explainAction.capture', tone: 'bg-accent-soft text-accent' },
		pass: { label: 'explainAction.pass', tone: 'bg-surface-2 text-fg-muted' },
		reject: { label: 'explainAction.reject', tone: 'bg-danger-soft text-danger' }
	};

	// The families the capture installs rules for; a socket or rule of fewer is marked with its own.
	const families = $derived(explanation.families.map((family) => family.family));
	const allSets = $derived(tproxySets(explanation));
	const sets = $derived(new Map(allSets.map((set) => [set.name, [...set.ipv4, ...set.ipv6]])));
	// One table when JumpWay decides alike for every family, else one for each family it decides
	// alike, with the filter rules installed for those families. A group JumpWay decides no rule of
	// has no JumpWay steps.
	interface Group {
		families: string[];
		process: boolean;
		rows: TPROXYRow[];
	}
	const groups = $derived.by((): Group[] => {
		const entries = explanation.process.length
			? explanation.process
			: [{ families, rules: { rules: [], sets: [] } }];
		return entries.map((entry) => {
			const system =
				entries.length > 1
					? explanation.rules.filter((rule) =>
							rule.families.some((family) => entry.families.includes(family))
						)
					: explanation.rules;
			return {
				families: entry.families,
				process: entry.rules.rules.length > 0,
				rows: tproxyRows(system, entry.rules.rules)
			};
		});
	});
	let shown = $state(0);
	const tab = $derived(Math.min(shown, Math.max(explanation.families.length - 1, 0)));

	// The families a socket or rule is installed for, when not all of them.
	function only(of: string[]): string | null {
		return of.length < families.length ? t('explainFamilyOnly', { family: of.join(', ') }) : null;
	}

	function socketText(socket: TPROXYExplanation['sockets'][number]): string {
		if (socket.network === 'tcp') return t('explainTCPListener', { port: socket.port });
		return socket.target
			? t('explainUDPPortSocket', { target: socket.target, port: socket.port })
			: t('explainUDPSocket', { port: socket.port });
	}

	function selectByKey(event: KeyboardEvent) {
		const step = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0;
		if (!step) return;
		event.preventDefault();
		shown = (tab + step + families.length) % families.length;
		document.getElementById(`tproxy-commands-tab-${shown}`)?.focus();
	}
</script>

<p class="text-xs text-fg-muted">
	{t('explainBackend', { backend: explanation.backend })}
	<span class="mx-1 text-fg-subtle">·</span>
	{t('explainFamilies', { list: families.join(', ') })}
</p>

<div data-explain-sockets>
	<h4 class="text-xs font-medium text-fg-muted">{t('explainSockets')}</h4>
	<ul class="mt-1 font-mono text-[12px]">
		{#each explanation.sockets as socket (socket.network + socket.target + ':' + socket.port)}
			<li>
				{socketText(socket)}
				{#if only(socket.families)}
					<span class="ml-1 font-sans text-warning">{only(socket.families)}</span>
				{/if}
			</li>
		{/each}
	</ul>
</div>

<!-- Each rule once, as both steps read it: the packet filter first, then JumpWay for what reaches it. -->
<div data-explain-rules>
	<h4 class="flex items-center gap-1 text-xs font-medium text-fg-muted">
		{t('explainRules')}
		<HelpTip concept={t('explainRules')} text={t('explainRulesHelp')} />
	</h4>
	{#each groups as group (group.families.join())}
		<div class="mt-1" data-explain-rules-families={group.families.join(',')}>
			{#if groups.length > 1}
				<p class="mb-1 text-xs text-warning">
					{t('explainFamilyOnly', { family: group.families.join(', ') })}
				</p>
			{/if}
			<div class="overflow-x-auto rounded-md border border-line">
				<table class="w-full min-w-[40rem] border-collapse text-left text-[12px]">
					<thead class="bg-surface-2 text-fg-muted">
						<tr>
							<th scope="col" class="w-8 px-2 py-1 font-medium">#</th>
							<th scope="col" class="px-2 py-1 font-medium">{t('explainColumnRule')}</th>
							<th scope="col" class="px-2 py-1 font-medium">{t('explainColumnFilter')}</th>
							<th scope="col" class="px-2 py-1 font-medium">{t('explainColumnJumpWay')}</th>
							<th scope="col" class="px-2 py-1 font-medium">{t('explainColumnMatch')}</th>
						</tr>
					</thead>
					<tbody>
						{#each group.rows as row, index (index)}
							<tr class="border-t border-line align-top" data-explain-rule={row.rule}>
								<td class="px-2 py-1 text-fg-subtle tabular-nums">{index + 1}</td>
								<td class="px-2 py-1 font-mono whitespace-nowrap text-fg">{row.rule}</td>
								<td class="px-2 py-1" data-filter-action>
									{#each row.system as entry, at (at)}
										<div class="flex flex-wrap items-center gap-1 [&+&]:mt-1">
											{#each entry.networks as network (network)}<NetworkBadge
													{network}
												/>{' '}{/each}
											<span
												class="rounded px-1.5 py-0.5 font-medium whitespace-nowrap {SYSTEM_ACTIONS[
													entry.action
												].tone}"
											>
												{t(SYSTEM_ACTIONS[entry.action].label, { port: entry.port ?? '' })}
											</span>
											{#if only(entry.families)}
												<span class="text-warning" data-family-only>{only(entry.families)}</span>
											{/if}
										</div>
									{:else}
										<span class="text-fg-subtle" data-filter-none>{t('explainNotInFilter')}</span>
									{/each}
								</td>
								<td class="px-2 py-1 whitespace-nowrap" data-process-action>
									{#if row.process}
										<span
											class="rounded px-1.5 py-0.5 font-medium {PROCESS_ACTIONS[row.process.action]
												.tone}"
										>
											{t(PROCESS_ACTIONS[row.process.action].label)}
										</span>
										{#if row.process.name}
											<span class="ml-1"><RuleRef name={row.process.name} /></span>
										{/if}
									{:else}
										<span class="text-fg-subtle">–</span>
									{/if}
								</td>
								<td class="px-2 py-1 text-fg">
									{#if row.process}
										<div class="flex flex-wrap items-center gap-1" data-condition="network">
											{#if row.process.network}<NetworkBadge
													network={row.process.network}
												/>{:else}{t('explainAnyNetwork')}{/if}
											{#if row.process.protocol}<span class="text-fg-muted"
													>· {row.process.protocol}</span
												>{/if}
										</div>
									{/if}
									<RuleConditions rule={row.process ?? row.system[0].rule} {sets} />
									{#each row.system as entry, at (at)}
										{#if entry.narrow?.length}
											<details class="text-fg-muted" data-system-narrow>
												<summary class="cursor-pointer select-none">
													{t('explainNarrow', { count: entry.narrow.length })}
												</summary>
												<div class="break-words">
													{#each entry.narrow as value, i (i)}{#if i > 0}{', '}{/if}<MatchValue
															{value}
															{sets}
														/>{/each}
												</div>
											</details>
										{/if}
									{/each}
									{#if row.system.some((entry) => entry.rule.sniffs)}
										<div class="text-fg-muted">{t('explainSystemSniffs')}</div>
									{:else if row.process?.sniffs}
										<div class="text-warning">{t('explainSniffs')}</div>
									{/if}
								</td>
							</tr>
						{/each}
						<tr class="border-t border-line align-top text-fg-muted" data-explain-rule="">
							<td class="px-2 py-1">–</td>
							<td class="px-2 py-1">{t('explainOtherwise')}</td>
							<td class="px-2 py-1 whitespace-nowrap">
								<span class="rounded px-1.5 py-0.5 font-medium {SYSTEM_ACTIONS.pass.tone}">
									{t(SYSTEM_ACTIONS.pass.label)}
								</span>
							</td>
							<td class="px-2 py-1 whitespace-nowrap">
								{#if group.process}
									<span class="rounded px-1.5 py-0.5 font-medium {PROCESS_ACTIONS.pass.tone}">
										{t(PROCESS_ACTIONS.pass.label)}
									</span>
								{:else}
									–
								{/if}
							</td>
							<td class="px-2 py-1">{t('explainOtherwiseMatch')}</td>
						</tr>
					</tbody>
				</table>
			</div>
			{#if !group.process}
				<p class="mt-1 text-xs text-fg-muted" data-process-none>{t('tproxyExplainProcessNone')}</p>
			{/if}
		</div>
	{/each}
	{#if allSets.length}
		<h5 class="mt-2 text-xs font-medium text-fg-muted">{t('explainSets')}</h5>
		<dl class="mt-1 grid gap-1 text-[12px]" data-system-sets>
			{#each allSets as set (set.name)}
				<div class="grid gap-x-2 sm:grid-cols-[8rem_1fr]">
					<dt class="font-mono text-fg">@{set.name}</dt>
					<dd class="break-words text-fg-muted">
						{#each families as family (family)}
							{@const networks = family === 'IPv6' ? set.ipv6 : set.ipv4}
							<div data-set-family={family}>
								<span class="text-fg-subtle">{family}</span>
								{#each networks as network, index (index)}{#if index > 0}{', '}{/if}<MatchValue
										value={network}
									/>{:else}{t('explainNoNetworks')}{/each}
							</div>
						{/each}
					</dd>
				</div>
			{/each}
		</dl>
	{/if}
</div>

<details class="group" data-explain-commands>
	<summary class="cursor-pointer text-xs font-medium text-fg-muted select-none">
		{t('explainCommands')}
	</summary>
	{#if families.length > 1}
		<div class="mt-2 flex gap-1" role="tablist" aria-label={t('explainCommands')}>
			{#each families as family, index (family)}
				<button
					type="button"
					role="tab"
					id="tproxy-commands-tab-{index}"
					aria-selected={tab === index}
					aria-controls="tproxy-commands-panel"
					tabindex={tab === index ? 0 : -1}
					class="rounded-md px-2 py-0.5 text-xs font-medium {tab === index
						? 'bg-accent-soft text-accent'
						: 'text-fg-muted hover:bg-surface-2'}"
					onclick={() => (shown = index)}
					onkeydown={selectByKey}
				>
					{family}
				</button>
			{/each}
		</div>
	{/if}
	{#if explanation.families[tab]}
		<div
			id="tproxy-commands-panel"
			role={families.length > 1 ? 'tabpanel' : undefined}
			aria-labelledby={families.length > 1 ? `tproxy-commands-tab-${tab}` : undefined}
			data-explain-family={explanation.families[tab].family}
		>
			{#each explanation.families[tab].system as part, index (index)}
				<p class="mt-2 font-mono text-[12px] text-fg-muted">
					# {part.command}
					{#if part.shared}
						<span class="ml-1 font-sans text-fg-subtle" data-part-shared>{t('explainShared')}</span>
					{/if}
				</p>
				<pre class="explain-text mt-1 max-h-64" data-explain-system>{part.text}</pre>
			{/each}
		</div>
	{/if}
</details>
