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
	import KeyValueTable from '$lib/components/KeyValueTable.svelte';
	import { extractErrorMessage } from '$lib/format';
	import { notify } from '$lib/notify';
	import { confirm } from '$lib/state/confirm.svelte';
	import { ensureRowIds, type KeyValueRow } from '$lib/rows';
	import { deleteEnvironment, getEnvironment, saveEnvironment } from '$lib/app-client';
	import { app } from '$lib/state/app.svelte';
	import { ui } from '$lib/state/ui.svelte';

	let envName = $state('');
	let envVars = $state<KeyValueRow[]>([]);

	async function load(name: string) {
		if (!name) {
			envName = '';
			envVars = [];
			return;
		}
		try {
			const env = await getEnvironment(name);
			envName = env.name;
			envVars = env.variables ? ensureRowIds(Object.entries(env.variables).map(([key, value]) => ({ key, value }))) : [];
		} catch (e) {
			notify.error(extractErrorMessage(e));
		}
	}

	$effect(() => {
		if (ui.environmentDialogOpen) void load(ui.environmentEditTarget);
	});

	async function save() {
		const name = envName.trim();
		if (!name) {
			notify.error('Enter an environment name.');
			return;
		}
		const vars: Record<string, string> = {};
		for (const v of envVars) {
			if (v.key?.trim()) vars[v.key.trim()] = v.value ?? '';
		}
		try {
			await saveEnvironment(name, vars);
			notify.success(`Saved environment "${name}".`);
			void app.refreshEnvironments();
		} catch (e) {
			notify.error(extractErrorMessage(e));
		}
	}

	async function remove() {
		const name = envName.trim();
		const confirmed = await confirm.ask({
			title: 'Delete environment?',
			description: `"${name}" and its variables will be removed. This cannot be undone.`,
			confirmLabel: 'Delete environment',
			destructive: true,
		});
		if (!confirmed) return;
		try {
			await deleteEnvironment(name);
			notify.success(`Deleted environment "${name}".`);
			void app.refreshEnvironments();
			ui.environmentDialogOpen = false;
		} catch (e) {
			notify.error(extractErrorMessage(e));
		}
	}
</script>

<Dialog bind:open={ui.environmentDialogOpen}>
	<DialogContent class="sm:max-w-xl">
		<DialogHeader>
			<DialogTitle>Environment</DialogTitle>
			<DialogDescription>{'Variables are merged into {{VAR}} expansion when a request is sent.'}</DialogDescription>
		</DialogHeader>
		<div class="space-y-3">
			<div class="flex items-center gap-2">
				<Label for="env-name-input" class="whitespace-nowrap text-sm">Name</Label>
				<Input id="env-name-input" type="text" placeholder="e.g. dev" bind:value={envName} class="w-48 font-mono" />
			</div>
			<KeyValueTable
				bind:rows={envVars}
				keyPlaceholder="Variable name"
				valuePlaceholder={'Value ({{NAME}} is replaced with this)'}
				addLabel="Add variable"
				rowLabel="variable"
				compact
				mono
			/>
		</div>
		<DialogFooter>
			{#if ui.environmentEditTarget}
				<Button variant="outline" class="mr-auto text-destructive" onclick={remove}>Delete</Button>
			{/if}
			<Button variant="outline" onclick={() => (ui.environmentDialogOpen = false)}>Close</Button>
			<Button onclick={save}>Save environment</Button>
		</DialogFooter>
	</DialogContent>
</Dialog>
