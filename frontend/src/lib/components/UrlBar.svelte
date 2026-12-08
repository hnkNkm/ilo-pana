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
	import { moveHighlight, suggestUrls } from '$lib/url-suggest';

	const httpMethods = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'];

	// History suggestions (a popover instead of a native datalist, whose
	// indicator glyph sat inside the field and scrolled the text).
	let open = $state(false);
	let highlighted = $state(-1);
	const suggestions = $derived(suggestUrls(app.historyUrls, request.url));
	const showSuggestions = $derived(open && suggestions.length > 0);

	function choose(url: string) {
		request.setUrl(url);
		open = false;
		highlighted = -1;
	}

	function onUrlKeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (showSuggestions && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
			e.preventDefault();
			highlighted = moveHighlight(highlighted, e.key === 'ArrowDown' ? 1 : -1, suggestions.length);
		} else if (e.key === 'Escape' && showSuggestions) {
			// Esc closes the list first; it must not also cancel a request.
			e.preventDefault();
			e.stopPropagation();
			open = false;
			highlighted = -1;
		} else if (e.key === 'Enter' && !e.metaKey && !e.ctrlKey) {
			e.preventDefault();
			if (showSuggestions && highlighted >= 0) choose(suggestions[highlighted]);
			else {
				open = false;
				void app.send();
			}
		}
	}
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
	<div class="relative min-w-0 flex-1">
		<Input
			id="request-url"
			type="text"
			inputmode="url"
			autocomplete="off"
			spellcheck={false}
			placeholder="Enter request URL (e.g., https://pokeapi.co/api/v2/pokemon/pikachu)"
			aria-label="Request URL"
			role="combobox"
			aria-expanded={showSuggestions}
			aria-controls="url-suggestions"
			aria-autocomplete="list"
			aria-activedescendant={highlighted >= 0 ? `url-suggestion-${highlighted}` : undefined}
			value={request.url}
			oninput={(e) => {
				request.setUrl(e.currentTarget.value);
				open = true;
				highlighted = -1;
			}}
			onfocus={() => (open = true)}
			onblur={() => (open = false)}
			onkeydown={onUrlKeydown}
			class="font-mono"
		/>
		{#if showSuggestions}
			<ul
				id="url-suggestions"
				role="listbox"
				aria-label="URL history"
				class="absolute inset-x-0 top-full z-40 mt-1 max-h-64 overflow-auto rounded-md border bg-popover py-1 text-popover-foreground shadow-md"
			>
				{#each suggestions as url, i (url)}
					<!-- mousedown keeps focus in the input so blur does not close the list first -->
					<li
						id={`url-suggestion-${i}`}
						role="option"
						aria-selected={i === highlighted}
						class="cursor-pointer truncate px-3 py-1.5 font-mono text-xs {i === highlighted ? 'bg-accent text-accent-foreground' : ''}"
						onmousedown={(e) => {
							e.preventDefault();
							choose(url);
						}}
					>
						{url}
					</li>
				{/each}
			</ul>
		{/if}
	</div>
	<!-- One button for both states, so keyboard focus stays on it while a request runs. -->
	<Button
		variant={app.isLoading ? 'outline' : 'default'}
		onclick={() => (app.isLoading ? app.cancel() : app.send())}
		disabled={!app.isLoading && (!request.url || !!request.blockedReason)}
		aria-busy={app.isLoading}
		title={app.isLoading ? 'Cancel the request (Esc)' : undefined}
		class="min-w-28"
	>
		{#if app.isLoading}
			<LoaderCircle class="mr-2 h-4 w-4 animate-spin motion-reduce:animate-none" aria-hidden="true" />
			Cancel
			<kbd class="ml-2 rounded bg-muted px-1 font-sans text-[10px] font-medium">Esc</kbd>
		{:else}
			<Send class="mr-2 h-4 w-4" aria-hidden="true" />
			Send
			<kbd class="ml-2 rounded bg-primary-foreground/20 px-1 font-sans text-[10px] font-medium">{shortcutLabel('send', ui.isMac)}</kbd>
		{/if}
	</Button>
	<Button variant="outline" size="icon" onclick={() => app.copyAsCurl()} disabled={!request.url} aria-label="Copy as cURL" title="Copy the current request as a curl command">
		<Copy class="h-4 w-4" />
	</Button>
</div>
