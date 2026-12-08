<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Select, SelectContent, SelectItem, SelectTrigger } from '$lib/components/ui/select';
	import Send from '@lucide/svelte/icons/send';
	import Copy from '@lucide/svelte/icons/copy';
	import { methodColorClass } from '$lib/format';
	import { request } from '$lib/state/request.svelte';
	import { app } from '$lib/state/app.svelte';

	const httpMethods = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'];
</script>

<div class="flex gap-3">
	<Select type="single" bind:value={request.method}>
		<SelectTrigger class="w-32 font-semibold border-2 hover:border-blue-300 focus:border-blue-500 transition-colors">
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
		aria-label="Request URL"
		value={request.url}
		oninput={(e) => request.setUrl(e.currentTarget.value)}
		list="url-history"
		class="flex-1 border-2 hover:border-blue-300 focus:border-blue-500 transition-colors font-mono"
	/>
	<datalist id="url-history">
		{#each app.historyUrls as u (u)}
			<option value={u}></option>
		{/each}
	</datalist>
	<Button
		onclick={() => app.send()}
		disabled={app.isLoading || !request.url || !!request.blockedReason}
		class="min-w-32 bg-gradient-to-r from-blue-600 to-blue-700 hover:from-blue-700 hover:to-blue-800 text-white font-semibold shadow-md transition-all transform hover:scale-105"
	>
		{#if app.isLoading}
			<span class="animate-spin mr-2">⟳</span>
			Sending...
		{:else}
			<Send class="mr-2 h-4 w-4" />
			Send Request
		{/if}
	</Button>
	<Button
		variant="outline"
		onclick={() => app.copyAsCurl()}
		disabled={!request.url}
		class="text-sm"
		title="Copy the current request as a curl command"
	>
		<Copy class="mr-2 h-4 w-4" />
		Copy as cURL
	</Button>
</div>
