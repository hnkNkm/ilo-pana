<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { getStatusColor, methodColorClass } from '$lib/format';
	import { app } from '$lib/state/app.svelte';
</script>

<div class="space-y-1">
	{#each app.history as entry (`${entry.method} ${entry.url}`)}
		<button
			class="flex w-full flex-col gap-0.5 rounded-md px-2 py-1.5 text-left outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
			onclick={() => app.restoreHistory(entry)}
			title={`Restore ${entry.method} ${entry.url}`}
		>
			<span class="flex items-center gap-2">
				<span class={`text-[11px] font-bold ${methodColorClass(entry.method)}`}>{entry.method}</span>
				{#if entry.outcome}
					{#if entry.outcome.status === 'cancelled'}
						<span class="rounded bg-muted px-1.5 text-[11px] font-semibold text-muted-foreground" title="Cancelled before a response arrived">cancelled</span>
					{:else if entry.outcome.status === 'error'}
						<span class="rounded bg-destructive px-1.5 text-[11px] font-semibold text-destructive-foreground" title="No response received">error</span>
					{:else}
						<span class={`rounded px-1.5 text-[11px] ${getStatusColor(entry.outcome.status)}`}>{entry.outcome.status}</span>
					{/if}
					<span class="text-[11px] text-muted-foreground">{entry.outcome.elapsedMs} ms</span>
				{/if}
				<span class="ml-auto text-[11px] text-muted-foreground">{new Date(entry.timestamp).toLocaleTimeString()}</span>
			</span>
			<span class="truncate font-mono text-xs">{entry.url}</span>
		</button>
	{:else}
		<p class="text-xs text-muted-foreground">Sent requests appear here.</p>
	{/each}
	{#if app.history.length > 0}
		<Button variant="ghost" size="sm" class="mt-1 h-7 w-full text-xs" onclick={() => app.clearHistory()}>Clear history</Button>
	{/if}
</div>
