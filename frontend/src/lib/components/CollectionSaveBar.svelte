<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import { app } from '$lib/state/app.svelte';

	let collectionName = $state('');
	let requestName = $state('');
	let openapiFileInput: HTMLInputElement | undefined = $state();

	async function importOpenApiFromFile() {
		const file = openapiFileInput?.files?.[0];
		if (!file) return;
		await app.importOpenApi(file, collectionName);
		if (openapiFileInput) openapiFileInput.value = '';
	}
</script>

<div class="flex flex-wrap items-end gap-3 rounded-lg border border-slate-200 dark:border-slate-800 p-3 bg-slate-50/50 dark:bg-slate-900/50">
	<div class="flex items-center gap-2">
		<Label for="collection-name-input" class="whitespace-nowrap text-sm">Collection</Label>
		<Input
			id="collection-name-input"
			type="text"
			placeholder="Collection name"
			bind:value={collectionName}
			class="w-40 font-mono"
		/>
	</div>
	<div class="flex items-center gap-2">
		<Label for="request-name-input" class="whitespace-nowrap text-sm">Request name</Label>
		<Input
			id="request-name-input"
			type="text"
			placeholder="e.g. get-pikachu"
			bind:value={requestName}
			class="w-48 font-mono"
		/>
	</div>
	<Button variant="outline" onclick={() => app.saveCurrentRequest(collectionName, requestName)} class="text-sm">
		Save Request
	</Button>
	<Button
		variant="outline"
		size="sm"
		onclick={() => app.importCollectionFromClipboard()}
		class="text-xs"
		title="Import a collection JSON from the clipboard"
	>
		Import from clipboard
	</Button>
	<Button
		variant="outline"
		size="sm"
		onclick={() => app.importCurlFromClipboard()}
		class="text-xs"
		title="Parse a curl command from the clipboard into the request"
	>
		Import cURL
	</Button>
	<Button
		variant="outline"
		size="sm"
		onclick={() => openapiFileInput?.click()}
		class="text-xs"
		title="Import endpoints from an OpenAPI (YAML/JSON) spec into this collection"
	>
		Import OpenAPI
	</Button>
	<input
		type="file"
		accept=".json,.yaml,.yml"
		class="hidden"
		bind:this={openapiFileInput}
		onchange={importOpenApiFromFile}
	/>
	{#if app.collectionError}
		<span class="text-xs text-red-600 dark:text-red-400">{app.collectionError}</span>
	{/if}
	{#if app.collectionMessage}
		<span class="text-xs text-green-600 dark:text-green-400">{app.collectionMessage}</span>
	{/if}
</div>
