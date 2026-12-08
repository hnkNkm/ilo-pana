<script lang="ts">
	import { Label } from '$lib/components/ui/label';
	import { Select, SelectContent, SelectItem, SelectTrigger } from '$lib/components/ui/select';
	import { request } from '$lib/state/request.svelte';
	import { app } from '$lib/state/app.svelte';
</script>

<div class="flex items-center gap-2">
	<Label for="environment-select-trigger" class="text-sm text-muted-foreground">Environment</Label>
	<Select type="single" value={request.environment} onValueChange={(v) => (request.environment = typeof v === 'string' ? v : '')}>
		<SelectTrigger class="h-8 w-40 font-mono text-sm" id="environment-select-trigger">
			<span class={request.environment ? 'text-success' : 'text-muted-foreground'}>
				{request.environment || 'None'}
			</span>
		</SelectTrigger>
		<SelectContent>
			<SelectItem value="">None</SelectItem>
			{#each app.environments as name (name)}
				<SelectItem value={name} class="font-mono">{name}</SelectItem>
			{/each}
		</SelectContent>
	</Select>
</div>
