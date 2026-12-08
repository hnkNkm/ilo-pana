<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import {
		Dialog,
		DialogContent,
		DialogDescription,
		DialogFooter,
		DialogHeader,
		DialogTitle,
	} from '$lib/components/ui/dialog';
	import { app } from '$lib/state/app.svelte';
	import { ui } from '$lib/state/ui.svelte';

	let collectionName = $state('');
	let requestName = $state('');

	async function save() {
		await app.saveCurrentRequest(collectionName, requestName);
		if (!app.collectionError) ui.saveDialogOpen = false;
	}
</script>

<Dialog bind:open={ui.saveDialogOpen}>
	<DialogContent class="sm:max-w-md">
		<DialogHeader>
			<DialogTitle>Save request</DialogTitle>
			<DialogDescription>Saves the method, URL, headers, body and variables to a collection. Secrets and files are not saved.</DialogDescription>
		</DialogHeader>
		<form
			class="space-y-3"
			onsubmit={(e) => {
				e.preventDefault();
				void save();
			}}
		>
			<div class="space-y-1">
				<Label for="collection-name-input" class="text-sm">Collection</Label>
				<Input id="collection-name-input" type="text" placeholder="Collection name" bind:value={collectionName} class="font-mono" />
			</div>
			<div class="space-y-1">
				<Label for="request-name-input" class="text-sm">Request name</Label>
				<Input id="request-name-input" type="text" placeholder="e.g. get-pikachu" bind:value={requestName} class="font-mono" />
			</div>
			{#if app.collectionError}
				<p class="text-xs text-destructive">{app.collectionError}</p>
			{/if}
			<DialogFooter>
				<Button type="button" variant="outline" onclick={() => (ui.saveDialogOpen = false)}>Cancel</Button>
				<Button type="submit">Save</Button>
			</DialogFooter>
		</form>
	</DialogContent>
</Dialog>
