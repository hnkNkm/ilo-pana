<script lang="ts">
	import {
		Dialog,
		DialogContent,
		DialogDescription,
		DialogHeader,
		DialogTitle,
	} from '$lib/components/ui/dialog';
	import { SHORTCUTS } from '$lib/shortcuts';
	import { ui } from '$lib/state/ui.svelte';
</script>

<Dialog bind:open={ui.shortcutsOpen}>
	<DialogContent class="sm:max-w-md">
		<DialogHeader>
			<DialogTitle>Keyboard shortcuts</DialogTitle>
			<DialogDescription>Cmd and Ctrl work interchangeably.</DialogDescription>
		</DialogHeader>
		<dl class="divide-y text-sm">
			{#each SHORTCUTS as s (s.id)}
				<div class="flex items-center justify-between gap-4 py-2">
					<dt>{s.description}</dt>
					<dd><kbd class="rounded border bg-muted px-1.5 py-0.5 font-mono text-xs">{ui.isMac ? s.mac : s.other}</kbd></dd>
				</div>
			{/each}
		</dl>
	</DialogContent>
</Dialog>
