<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Checkbox } from '$lib/components/ui/checkbox';
	import { Input } from '$lib/components/ui/input';
	import Plus from '@lucide/svelte/icons/plus';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import { newKeyValueRow, type KeyValueRow } from '$lib/rows';

	type Row = KeyValueRow & { enabled?: boolean };

	let {
		rows = $bindable(),
		showEnabled = false,
		keyPlaceholder = 'Name',
		valuePlaceholder = 'Value',
		addLabel = 'Add',
		rowLabel = 'row',
		compact = false,
		mono = false,
		onchange,
	}: {
		rows: Row[];
		/** Show an enable/disable checkbox per row (rows then carry `enabled`). */
		showEnabled?: boolean;
		keyPlaceholder?: string;
		valuePlaceholder?: string;
		addLabel?: string;
		/** Noun used in accessible labels, e.g. "header". */
		rowLabel?: string;
		/** Small inline add button instead of the full-width one. */
		compact?: boolean;
		mono?: boolean;
		/** Called after any change to the rows (edit, toggle or remove; adding a blank row changes nothing). */
		onchange?: () => void;
	} = $props();

	const inputClass = $derived(`flex-1 ${mono ? 'font-mono' : ''}`);

	function add() {
		rows = [...rows, showEnabled ? { ...newKeyValueRow(), enabled: true } : newKeyValueRow()];
	}

	function remove(id: string) {
		rows = rows.filter((r) => r.id !== id);
		onchange?.();
	}

	function edit(row: Row, field: 'key' | 'value', value: string) {
		row[field] = value;
		onchange?.();
	}

	function toggle(row: Row, enabled: boolean) {
		row.enabled = enabled;
		onchange?.();
	}
</script>

<div class="space-y-2">
	{#each rows as row, i (row.id)}
		<div class="flex gap-2 items-center">
			{#if showEnabled}
				<Checkbox
					checked={row.enabled ?? true}
					onCheckedChange={(v) => toggle(row, v === true)}
					aria-label={`Enable ${rowLabel} ${i + 1}`}
					title={`Enable / disable this ${rowLabel}`}
				/>
			{/if}
			<Input
				placeholder={keyPlaceholder}
				aria-label={`${keyPlaceholder} ${i + 1}`}
				value={row.key}
				oninput={(e) => edit(row, 'key', e.currentTarget.value)}
				class={inputClass}
			/>
			<Input
				placeholder={valuePlaceholder}
				aria-label={`${valuePlaceholder} ${i + 1}`}
				value={row.value}
				oninput={(e) => edit(row, 'value', e.currentTarget.value)}
				class={inputClass}
			/>
			<Button variant="outline" size="icon" onclick={() => remove(row.id)} aria-label={`Remove ${rowLabel} ${i + 1}`} title={`Remove ${rowLabel}`}>
				<Trash2 class="h-4 w-4" />
			</Button>
		</div>
	{/each}
</div>
{#if compact}
	<Button variant="ghost" size="sm" class="text-xs" onclick={add}>+ {addLabel}</Button>
{:else}
	<Button variant="outline" onclick={add} class="w-full">
		<Plus class="mr-2 h-4 w-4" />
		{addLabel}
	</Button>
{/if}
