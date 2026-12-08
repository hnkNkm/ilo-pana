<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Badge } from '$lib/components/ui/badge';
	import Plus from '@lucide/svelte/icons/plus';
	import { app } from '$lib/state/app.svelte';
	import { request } from '$lib/state/request.svelte';
	import { ui } from '$lib/state/ui.svelte';
</script>

<div class="space-y-1">
	{#each app.environments as name (name)}
		<div class="flex items-center gap-1 rounded-md px-2 py-1 hover:bg-accent">
			<span class="min-w-0 flex-1 truncate font-mono text-sm" title={name}>{name}</span>
			{#if name === request.environment}
				<Badge variant="outline" class="border-success text-[10px] text-success">active</Badge>
			{:else}
				<Button variant="ghost" size="sm" class="h-6 px-2 text-xs" onclick={() => (request.environment = name)} title="Use this environment for requests" aria-label={`Use environment ${name}`}>Use</Button>
			{/if}
			<Button variant="ghost" size="sm" class="h-6 px-2 text-xs" onclick={() => ui.openEnvironmentEditor(name)} title="Edit environment" aria-label={`Edit environment ${name}`}>Edit</Button>
		</div>
	{:else}
		<p class="text-xs text-muted-foreground">{'Named sets of variables merged into {{VAR}} expansion.'}</p>
	{/each}
	<Button variant="outline" size="sm" class="mt-1 h-7 w-full text-xs" onclick={() => ui.openEnvironmentEditor('')}>
		<Plus class="mr-1 h-3.5 w-3.5" /> New environment
	</Button>
</div>
