<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import {
		Dialog,
		DialogContent,
		DialogDescription,
		DialogFooter,
		DialogHeader,
		DialogTitle,
	} from '$lib/components/ui/dialog';
	import { confirm } from '$lib/state/confirm.svelte';
</script>

<Dialog
	open={confirm.pending !== null}
	onOpenChange={(open) => {
		if (!open) confirm.settle(false);
	}}
>
	<DialogContent class="sm:max-w-md" showCloseButton={false}>
		{#if confirm.pending}
			<DialogHeader>
				<DialogTitle>{confirm.pending.title}</DialogTitle>
				<DialogDescription>{confirm.pending.description}</DialogDescription>
			</DialogHeader>
			<DialogFooter>
				<Button variant="outline" onclick={() => confirm.settle(false)}>Cancel</Button>
				<Button
					variant={confirm.pending.destructive ? 'destructive' : 'default'}
					onclick={() => confirm.settle(true)}
				>
					{confirm.pending.confirmLabel}
				</Button>
			</DialogFooter>
		{/if}
	</DialogContent>
</Dialog>
