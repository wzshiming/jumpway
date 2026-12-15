<script lang="ts">
	import { ruleConditions } from '../../explainRules';
	import { t, type MessageKey } from '../../i18n.svelte';
	import type { TPROXYExplanation, TPROXYRule } from '../../types';
	import ProcessRules from './ProcessRules.svelte';

	interface Props {
		explanation: TPROXYExplanation;
	}

	let { explanation }: Props = $props();

	const ACTIONS: Record<TPROXYRule['action'], { label: MessageKey; tone: string }> = {
		capture: { label: 'explainAction.redirect', tone: 'bg-accent-soft text-accent' },
		pass: { label: 'explainAction.pass', tone: 'bg-surface-2 text-fg-muted' },
		reject: { label: 'explainAction.reject', tone: 'bg-danger-soft text-danger' }
	};

	// The families the capture installs rules for; a socket or rule of fewer is marked with its own.
	const families = $derived(explanation.families.map((family) => family.family));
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

<div data-explain-system-rules>
	<h4 class="text-xs font-medium text-fg-muted">{t('explainSystem')}</h4>
	<p class="mt-0.5 text-xs text-fg-subtle">{t('explainSystemHint')}</p>
	<div class="mt-1 overflow-x-auto rounded-md border border-line">
		<table class="w-full min-w-[36rem] border-collapse text-left text-[12px]">
			<thead class="bg-surface-2 text-fg-muted">
				<tr>
					<th scope="col" class="w-8 px-2 py-1 font-medium">#</th>
					<th scope="col" class="px-2 py-1 font-medium">{t('explainColumnRule')}</th>
					<th scope="col" class="px-2 py-1 font-medium">{t('explainColumnAction')}</th>
					<th scope="col" class="px-2 py-1 font-medium">{t('explainColumnMatch')}</th>
				</tr>
			</thead>
			<tbody>
				{#each explanation.rules as rule, index (index)}
					<tr class="border-t border-line align-top" data-system-rule>
						<td class="px-2 py-1 text-fg-subtle tabular-nums">{index + 1}</td>
						<td class="px-2 py-1 font-mono whitespace-nowrap text-fg">{rule.rule.rule}</td>
						<td class="px-2 py-1 whitespace-nowrap">
							<span class="rounded px-1.5 py-0.5 font-medium {ACTIONS[rule.action].tone}">
								{t(ACTIONS[rule.action].label, { port: rule.port ?? '' })}
							</span>
						</td>
						<td class="px-2 py-1 text-fg">
							<div>
								{rule.networks.map((network) => network.toUpperCase()).join(', ')}
								{#if only(rule.families)}
									<span class="ml-1 text-warning" data-family-only>{only(rule.families)}</span>
								{/if}
							</div>
							{#each ruleConditions(rule.rule) as line (line)}
								<div class="break-words">{line}</div>
							{/each}
							{#if rule.narrow?.length}
								<details class="text-fg-muted" data-system-narrow>
									<summary class="cursor-pointer select-none">
										{t('explainNarrow', { count: rule.narrow.length })}
									</summary>
									<div class="font-mono break-words">{rule.narrow.join(', ')}</div>
								</details>
							{/if}
							{#if rule.rule.sniffs}
								<div class="text-fg-muted">{t('explainSystemSniffs')}</div>
							{/if}
						</td>
					</tr>
				{/each}
				<tr class="border-t border-line align-top text-fg-muted" data-system-rule="otherwise">
					<td class="px-2 py-1">–</td>
					<td class="px-2 py-1">{t('explainOtherwise')}</td>
					<td class="px-2 py-1 whitespace-nowrap">
						<span class="rounded px-1.5 py-0.5 font-medium {ACTIONS.pass.tone}">
							{t(ACTIONS.pass.label)}
						</span>
					</td>
					<td class="px-2 py-1">{t('explainOtherwiseMatch')}</td>
				</tr>
			</tbody>
		</table>
	</div>
	{#if explanation.sets.length}
		<h5 class="mt-2 text-xs font-medium text-fg-muted">{t('explainSets')}</h5>
		<dl class="mt-1 grid gap-1 text-[12px]" data-system-sets>
			{#each explanation.sets as set (set.name)}
				<div class="grid gap-x-2 sm:grid-cols-[8rem_1fr]">
					<dt class="font-mono text-fg">@{set.name}</dt>
					<dd class="font-mono break-words text-fg-muted">
						{#each families as family (family)}
							{@const networks = family === 'IPv6' ? set.ipv6 : set.ipv4}
							<div data-set-family={family}>
								<span class="font-sans text-fg-subtle">{family}</span>
								{networks.length ? networks.join(', ') : t('explainNoNetworks')}
							</div>
						{/each}
					</dd>
				</div>
			{/each}
		</dl>
	{/if}
</div>

{#each explanation.process as process (process.families.join())}
	<div data-explain-process-families={process.families.join(',')}>
		{#if explanation.process.length > 1}
			<p class="mb-1 text-xs text-warning">
				{t('explainFamilyOnly', { family: process.families.join(', ') })}
			</p>
		{/if}
		<ProcessRules process={process.rules} none={t('tproxyExplainProcessNone')} />
	</div>
{/each}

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
