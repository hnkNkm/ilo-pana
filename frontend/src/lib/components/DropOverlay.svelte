<script lang="ts">
	import Upload from '@lucide/svelte/icons/upload';
	import { ui } from '$lib/state/ui.svelte';
</script>

{#if ui.dragging}
	<div class="pointer-events-none fixed inset-0 z-50 flex items-center justify-center bg-background/80 p-6" aria-hidden="true">
		<div class="flex max-w-md flex-col items-center gap-2 rounded-lg border-2 border-dashed border-primary bg-card px-10 py-8 text-center">
			<Upload class="h-8 w-8" />
			<p class="font-medium">Drop to import</p>
			<p class="text-sm text-muted-foreground">A collection (.json), OpenAPI spec (.yaml, .yml, .json) or cURL command (.sh, .curl, .txt)</p>
		</div>
	</div>
{/if}
