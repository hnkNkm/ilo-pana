<script lang="ts">
	import {
		DropdownMenu,
		DropdownMenuContent,
		DropdownMenuItem,
		DropdownMenuSeparator,
		DropdownMenuTrigger,
	} from '$lib/components/ui/dropdown-menu';
	import { buttonVariants } from '$lib/components/ui/button';
	import Upload from '@lucide/svelte/icons/upload';
	import { app } from '$lib/state/app.svelte';
</script>

<DropdownMenu>
	<DropdownMenuTrigger class={buttonVariants({ variant: 'outline', size: 'sm' })}>
		<Upload class="h-4 w-4" /> Import
	</DropdownMenuTrigger>
	<DropdownMenuContent align="end">
		<DropdownMenuItem onSelect={() => app.importFromClipboard('curl')}>cURL command from clipboard</DropdownMenuItem>
		<DropdownMenuItem onSelect={() => app.importFromClipboard('collection')}>Collection JSON from clipboard</DropdownMenuItem>
		<DropdownMenuSeparator />
		<DropdownMenuItem onSelect={() => app.importFromFile('curl')}>cURL file…</DropdownMenuItem>
		<DropdownMenuItem onSelect={() => app.importFromFile('collection')}>Collection file…</DropdownMenuItem>
		<DropdownMenuItem onSelect={() => app.importFromFile('openapi')}>OpenAPI file…</DropdownMenuItem>
	</DropdownMenuContent>
</DropdownMenu>
