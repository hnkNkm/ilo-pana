<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import Copy from '@lucide/svelte/icons/copy';
	import Download from '@lucide/svelte/icons/download';
	import { methodColorClass } from '$lib/format';
	import { app } from '$lib/state/app.svelte';
</script>

<div class="space-y-2">
	{#each app.collections as c (c.name)}
		<div class="rounded-md border">
			<div class="flex items-center justify-between gap-1 border-b bg-muted/50 py-1 pl-2 pr-1">
				<span class="truncate text-sm font-medium" title={c.name}>{c.name}</span>
				<div class="flex shrink-0 items-center">
					<Button variant="ghost" size="icon" class="h-7 w-7" onclick={() => app.exportCollection(c)} aria-label={`Copy collection ${c.name} as JSON`} title="Copy collection JSON to clipboard">
						<Copy class="h-3.5 w-3.5" />
					</Button>
					<Button variant="ghost" size="icon" class="h-7 w-7" onclick={() => app.exportCollectionToFile(c)} aria-label={`Save collection ${c.name} to a file`} title="Save collection to a file">
						<Download class="h-3.5 w-3.5" />
					</Button>
					<Button variant="ghost" size="icon" class="h-7 w-7 text-destructive" onclick={() => app.removeCollection(c)} aria-label={`Delete collection ${c.name}`} title="Delete collection">
						<Trash2 class="h-3.5 w-3.5" />
					</Button>
				</div>
			</div>
			<ul class="divide-y">
				{#each c.requests as req (req.name)}
					<li class="flex items-center gap-1 pr-1 hover:bg-accent">
						<button
							class="flex min-w-0 flex-1 items-center gap-2 rounded-md px-2 py-1.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
							onclick={(e) => app.loadSavedRequest(req, c.name, e.metaKey || e.ctrlKey)}
							onauxclick={(e) => e.button === 1 && app.loadSavedRequest(req, c.name, true)}
							title={`Load ${req.method} ${req.url} (Cmd/Ctrl-click: in a new tab)`}
						>
							<span class={`w-11 shrink-0 text-right text-[11px] font-bold ${methodColorClass(req.method)}`}>{req.method}</span>
							<span class="truncate text-sm">{req.name}</span>
						</button>
						<Button variant="ghost" size="icon" class="h-6 w-6 shrink-0" onclick={() => app.removeSavedRequest(c, req)} aria-label={`Delete request ${req.name}`} title="Delete request">
							<Trash2 class="h-3.5 w-3.5" />
						</Button>
					</li>
				{/each}
			</ul>
		</div>
	{:else}
		<p class="text-xs text-muted-foreground">No collections yet. Use Save in the request bar.</p>
	{/each}
</div>
