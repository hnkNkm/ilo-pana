<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Checkbox } from '$lib/components/ui/checkbox';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import Save from '@lucide/svelte/icons/save';
	import ImportMenu from '$lib/components/ImportMenu.svelte';
	import TransportOptions from '$lib/components/TransportOptions.svelte';
	import { request } from '$lib/state/request.svelte';
	import { ui } from '$lib/state/ui.svelte';
</script>

<div class="flex flex-col gap-2">
	<div class="flex flex-wrap items-center gap-x-4 gap-y-2">
		<div class="flex items-center gap-2">
			<Label for="timeout-input" class="whitespace-nowrap text-sm">Timeout (s)</Label>
			<Input
				id="timeout-input"
				type="number"
				min="1"
				max="300"
				bind:value={request.timeoutSec}
				class="h-8 w-20 text-right font-mono"
			/>
			{#if request.timeoutSec !== request.effectiveTimeout}
				<span class="whitespace-nowrap text-xs text-warning">Will be sent as {request.effectiveTimeout}s</span>
			{/if}
		</div>
		<div class="flex items-center gap-2">
			<Label for="session-name-input" class="whitespace-nowrap text-sm">Session</Label>
			<Input
				id="session-name-input"
				type="text"
				placeholder="optional"
				bind:value={request.sessionName}
				class="h-8 w-36 font-mono"
			/>
			<Checkbox id="session-new" bind:checked={request.sessionNew} />
			<Label for="session-new" class="cursor-pointer whitespace-nowrap text-sm" title="Discard the stored cookies and headers of this session before sending">New session</Label>
		</div>
		<div class="ml-auto flex items-center gap-2">
			<Button variant="outline" size="sm" onclick={() => (ui.saveDialogOpen = true)}>
				<Save class="h-4 w-4" /> Save
			</Button>
			<ImportMenu />
		</div>
	</div>
	<TransportOptions />
</div>
