<script lang="ts">
	import Field from '../../lib/components/ui/Field.svelte';

	// An endpoint's address, a host and a port side by side, on either side of a rule. Each field
	// with a default to go back to gets a reset button.
	interface Props {
		// The prefix of the fields' ids: `${id}-host` and `${id}-port`.
		id: string;
		host: string;
		port: string;
		hostLabel: string;
		hostHint: string;
		portLabel: string;
		hostDefault: string;
		// A port with no default (a forward target has to name one) has nothing to reset to.
		portDefault?: string;
		portError: string | null;
		// Typing the port, or resetting it, clears its error.
		clearPortError: () => void;
	}

	let {
		id,
		host = $bindable(),
		port = $bindable(),
		hostLabel,
		hostHint,
		portLabel,
		hostDefault,
		portDefault,
		portError,
		clearPortError
	}: Props = $props();
</script>

<div class="mt-4 grid gap-4 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
	<Field
		id="{id}-host"
		label={hostLabel}
		hint={hostHint}
		changed={host !== hostDefault}
		onreset={() => (host = hostDefault)}
	>
		{#snippet children({ describedBy })}
			<input
				id="{id}-host"
				class="input font-mono text-[13px]"
				type="text"
				bind:value={host}
				placeholder="127.0.0.1"
				aria-describedby={describedBy}
				spellcheck="false"
			/>
		{/snippet}
	</Field>
	<Field
		id="{id}-port"
		label={portLabel}
		changed={portDefault !== undefined && port.trim() !== portDefault}
		onreset={() => {
			port = portDefault ?? port;
			clearPortError();
		}}
		error={portError}
	>
		{#snippet children({ describedBy, invalid })}
			<input
				id="{id}-port"
				class="input font-mono text-[13px]"
				type="text"
				inputmode="numeric"
				bind:value={port}
				oninput={clearPortError}
				required
				aria-invalid={invalid || undefined}
				aria-describedby={describedBy}
			/>
		{/snippet}
	</Field>
</div>
