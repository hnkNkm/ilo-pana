<script lang="ts">
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import { Select, SelectContent, SelectItem, SelectTrigger } from '$lib/components/ui/select';
	import { Badge } from '$lib/components/ui/badge';
	import { request } from '$lib/state/request.svelte';
	import { app } from '$lib/state/app.svelte';
</script>

<div class="flex flex-wrap items-end gap-3">
	<div class="flex items-center gap-2">
		<Label for="timeout-input" class="whitespace-nowrap text-sm">Timeout (s)</Label>
		<Input
			id="timeout-input"
			type="number"
			min="1"
			max="300"
			bind:value={request.timeoutSec}
			class="w-24 text-right font-mono"
		/>
		{#if request.timeoutSec !== request.effectiveTimeout}
			<span class="text-xs text-amber-600 dark:text-amber-400 whitespace-nowrap">Will be sent as {request.effectiveTimeout}s</span>
		{/if}
	</div>
	<div class="flex items-center gap-2">
		<Label for="session-name-input" class="whitespace-nowrap text-sm">Session</Label>
		<Input
			id="session-name-input"
			type="text"
			placeholder="Session name (optional)"
			bind:value={request.sessionName}
			class="w-48 font-mono"
		/>
		<label class="flex items-center gap-2 text-sm cursor-pointer">
			<input type="checkbox" bind:checked={request.sessionNew} class="h-4 w-4" />
			New session
		</label>
	</div>
	<div class="flex items-center gap-2">
		<Label for="environment-select" class="whitespace-nowrap text-sm">Environment</Label>
		<Select type="single" value={request.environment} onValueChange={(v) => (request.environment = typeof v === 'string' ? v : '')}>
			<SelectTrigger class="w-44 font-mono text-sm" id="environment-select-trigger">
				<span class={request.environment ? 'text-emerald-600' : 'text-slate-400'}>
					{request.environment || 'No Environment'}
				</span>
			</SelectTrigger>
			<SelectContent>
				<SelectItem value="">No Environment</SelectItem>
				{#each app.environments as name (name)}
					<SelectItem value={name} class="font-mono">{name}</SelectItem>
				{/each}
			</SelectContent>
		</Select>
		{#if request.environment}
			<Badge variant="outline" class="text-xs bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-400">
				Using {request.environment} variables
			</Badge>
		{/if}
	</div>
</div>
