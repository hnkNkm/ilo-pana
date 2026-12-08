<script lang="ts">
	import { app } from '$lib/state/app.svelte';
	import { request } from '$lib/state/request.svelte';
	import { resolveVariables, scanVariables, SECRET_PLACEHOLDER } from '$lib/variables';

	// Shown only when the URL uses variables: what the URL becomes with the
	// selected environment and the request's variables. Secrets stay masked.
	const resolved = $derived(scanVariables(request.url).length > 0 ? resolveVariables(request.url, app.variables) : null);
</script>

{#if resolved}
	<div class="space-y-0.5 text-xs" role="group" aria-label="Resolved URL">
		<p class="flex gap-2">
			<span class="shrink-0 text-muted-foreground">Resolved URL</span>
			<span class="min-w-0 break-all font-mono">{resolved.text}</span>
		</p>
		{#if resolved.undefinedNames.length > 0}
			<p class="text-warning" role="status">
				Not defined: {resolved.undefinedNames.map((n) => `{{${n}}}`).join(', ')}. They are sent as written.
			</p>
		{/if}
		{#if resolved.masked}
			<p class="text-muted-foreground">Secret values are shown as {SECRET_PLACEHOLDER}.</p>
		{/if}
	</div>
{/if}
