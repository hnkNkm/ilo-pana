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
	import CollectionCombobox from '$lib/components/CollectionCombobox.svelte';
	import { saveNotice } from '$lib/collection-rules';
	import { app } from '$lib/state/app.svelte';
	import { ui } from '$lib/state/ui.svelte';

	let collectionName = $state('');
	let requestName = $state('');

	// Opening starts from where the request came from (or was last saved), keeping the last collection otherwise.
	$effect(() => {
		if (!ui.saveDialogOpen) return;
		if (app.savedAs) {
			collectionName = app.savedAs.collection;
			requestName = app.savedAs.name;
		} else {
			requestName = '';
		}
	});

	const notice = $derived(saveNotice(app.collections, collectionName, requestName));

	async function save() {
		// The submit button reads "Overwrite" in this case, which is the confirmation.
		const overwriteConfirmed = notice.kind === 'overwrite';
		if (await app.saveCurrentRequest(collectionName, requestName, { overwriteConfirmed })) ui.saveDialogOpen = false;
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
				<CollectionCombobox id="collection-name-input" bind:value={collectionName} />
			</div>
			<div class="space-y-1">
				<Label for="request-name-input" class="text-sm">Request name</Label>
				<Input id="request-name-input" type="text" placeholder="e.g. get-pikachu" bind:value={requestName} class="font-mono" />
			</div>
			{#if notice.kind !== 'none'}
				<p class="text-xs {notice.kind === 'overwrite' ? 'font-medium text-warning' : 'text-muted-foreground'}" role="status">{notice.text}</p>
			{/if}
			<DialogFooter>
				<Button type="button" variant="outline" onclick={() => (ui.saveDialogOpen = false)}>Cancel</Button>
				<Button type="submit" variant={notice.kind === 'overwrite' ? 'destructive' : 'default'}>
					{notice.kind === 'overwrite' ? 'Overwrite' : 'Save'}
				</Button>
			</DialogFooter>
		</form>
	</DialogContent>
</Dialog>
