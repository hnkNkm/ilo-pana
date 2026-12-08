<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import X from '@lucide/svelte/icons/x';
	import { getStatusColor, methodColorClass } from '$lib/format';
	import { filterHistory, groupHistoryByDay } from '$lib/history';
	import { app } from '$lib/state/app.svelte';

	let filter = $state('');

	const filtered = $derived(filterHistory(app.history, filter));
	const days = $derived(groupHistoryByDay(filtered));
</script>

<div class="space-y-2">
	{#if app.history.length > 0}
		<Input
			type="search"
			bind:value={filter}
			placeholder="Filter: method, URL, 404, 2xx"
			aria-label="Filter history"
			class="h-8 text-xs"
		/>
	{/if}
	{#each days as day (day.key)}
		<section class="space-y-1" aria-label={day.label}>
			<h4 class="px-2 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">{day.label}</h4>
			{#each day.entries as entry (`${entry.method} ${entry.url}`)}
				<div class="group flex items-start gap-0.5 rounded-md hover:bg-accent focus-within:bg-accent">
					<button
						class="flex min-w-0 flex-1 flex-col gap-0.5 rounded-md px-2 py-1.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring"
						onclick={(e) => app.restoreHistory(entry, e.metaKey || e.ctrlKey)}
						onauxclick={(e) => e.button === 1 && app.restoreHistory(entry, true)}
						title={`Restore ${entry.method} ${entry.url} (Cmd/Ctrl-click: in a new tab)`}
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
							{#if entry.timestamp}
								<span class="ml-auto text-[11px] text-muted-foreground">{new Date(entry.timestamp).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}</span>
							{/if}
						</span>
						<span class="truncate font-mono text-xs">{entry.url}</span>
					</button>
					<Button
						variant="ghost"
						size="icon"
						class="mt-1 h-6 w-6 shrink-0 opacity-0 focus-visible:opacity-100 group-focus-within:opacity-100 group-hover:opacity-100"
						onclick={() => app.deleteHistoryEntry(entry)}
						aria-label={`Remove ${entry.method} ${entry.url} from history`}
						title="Remove from history"
					>
						<X class="h-3.5 w-3.5" />
					</Button>
				</div>
			{/each}
		</section>
	{:else}
		{#if app.history.length === 0}
			<p class="text-xs text-muted-foreground">Sent requests appear here.</p>
		{:else}
			<p class="text-xs text-muted-foreground" role="status">No request matches "{filter}".</p>
		{/if}
	{/each}
	{#if app.history.length > 0}
		<Button variant="ghost" size="sm" class="mt-1 h-7 w-full text-xs" onclick={() => app.clearHistory()}>Clear history</Button>
	{/if}
</div>
