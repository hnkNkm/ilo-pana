<script lang="ts">
	import {
		DropdownMenu,
		DropdownMenuContent,
		DropdownMenuItem,
		DropdownMenuTrigger,
	} from '$lib/components/ui/dropdown-menu';
	import { buttonVariants } from '$lib/components/ui/button';
	import Upload from '@lucide/svelte/icons/upload';
	import { app } from '$lib/state/app.svelte';

	let openapiFileInput: HTMLInputElement | undefined = $state();

	async function importOpenApiFromFile() {
		const file = openapiFileInput?.files?.[0];
		if (!file) return;
		await app.importOpenApi(file, '');
		if (openapiFileInput) openapiFileInput.value = '';
	}
</script>

<DropdownMenu>
	<DropdownMenuTrigger class={buttonVariants({ variant: 'outline', size: 'sm' })}>
		<Upload class="h-4 w-4" /> Import
	</DropdownMenuTrigger>
	<DropdownMenuContent align="end">
		<DropdownMenuItem onSelect={() => app.importCurlFromClipboard()}>cURL command from clipboard</DropdownMenuItem>
		<DropdownMenuItem onSelect={() => app.importCollectionFromClipboard()}>Collection JSON from clipboard</DropdownMenuItem>
		<DropdownMenuItem onSelect={() => openapiFileInput?.click()}>OpenAPI file…</DropdownMenuItem>
	</DropdownMenuContent>
</DropdownMenu>
<input
	type="file"
	accept=".json,.yaml,.yml"
	class="hidden"
	aria-label="OpenAPI file"
	bind:this={openapiFileInput}
	onchange={importOpenApiFromFile}
/>
