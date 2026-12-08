<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Select, SelectContent, SelectItem, SelectTrigger } from '$lib/components/ui/select';
	import Send from '@lucide/svelte/icons/send';
	import Copy from '@lucide/svelte/icons/copy';
	import LoaderCircle from '@lucide/svelte/icons/loader-circle';
	import { methodColorClass } from '$lib/format';
	import { request } from '$lib/state/request.svelte';
	import { app } from '$lib/state/app.svelte';
	import { ui } from '$lib/state/ui.svelte';
	import { shortcutLabel } from '$lib/shortcuts';

	const httpMethods = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'];
</script>

<div class="flex gap-2">
	<Select type="single" bind:value={request.method}>
		<SelectTrigger class="w-28 font-semibold" aria-label="HTTP method">
			<span class={methodColorClass(request.method)}>
				{request.method || 'GET'}
			</span>
		</SelectTrigger>
		<SelectContent>
			{#each httpMethods as m (m)}
				<SelectItem value={m} class="font-medium">
					<span class={methodColorClass(m)}>
						{m}
					</span>
				</SelectItem>
			{/each}
		</SelectContent>
	</Select>
	<Input
		type="url"
		placeholder="Enter request URL (e.g., https://pokeapi.co/api/v2/pokemon/pikachu)"
		id="request-url"
		aria-label="Request URL"
		value={request.url}
		oninput={(e) => request.setUrl(e.currentTarget.value)}
		onkeydown={(e) => {
			// Plain Enter sends; Cmd/Ctrl+Enter is handled globally. Ignore Enter that confirms IME text.
			if (e.key === 'Enter' && !e.metaKey && !e.ctrlKey && !e.isComposing) {
				e.preventDefault();
				void app.send();
			}
		}}
		list="url-history"
		class="min-w-0 flex-1 font-mono"
	/>
	<datalist id="url-history">
		{#each app.historyUrls as u (u)}
			<option value={u}></option>
		{/each}
	</datalist>
	{#if app.isLoading}
		<Button variant="outline" onclick={() => app.cancel()} class="min-w-28" title="Cancel the request (Esc)">
			<LoaderCircle class="mr-2 h-4 w-4 animate-spin" />
			Cancel
			<kbd class="ml-2 rounded bg-muted px-1 font-sans text-[10px] font-medium">Esc</kbd>
		</Button>
	{:else}
		<Button onclick={() => app.send()} disabled={!request.url || !!request.blockedReason} class="min-w-28">
			<Send class="mr-2 h-4 w-4" />
			Send
			<kbd class="ml-2 rounded bg-primary-foreground/20 px-1 font-sans text-[10px] font-medium">{shortcutLabel('send', ui.isMac)}</kbd>
		</Button>
	{/if}
	<Button variant="outline" onclick={() => app.copyAsCurl()} disabled={!request.url} title="Copy the current request as a curl command">
		<Copy class="mr-2 h-4 w-4" />
		cURL
	</Button>
</div>
