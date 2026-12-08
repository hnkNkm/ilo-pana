<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Checkbox } from '$lib/components/ui/checkbox';
	import { Input } from '$lib/components/ui/input';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import Plus from '@lucide/svelte/icons/plus';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import VarField from '$lib/components/VarField.svelte';
	import { duplicateKeys, newKeyValueRow, type KeyValueRow } from '$lib/rows';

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
		variableValues = false,
		warnDuplicates = false,
		onchange,
	}: {
		rows: Row[];
		/** Show an enable/disable checkbox per row (disabled rows are kept but not sent). */
		showEnabled?: boolean;
		keyPlaceholder?: string;
		valuePlaceholder?: string;
		addLabel?: string;
		/** Noun used in accessible labels, e.g. "header". */
		rowLabel?: string;
		/** Small inline add button instead of the full-width one. */
		compact?: boolean;
		mono?: boolean;
		/** Values understand {{VAR}}: highlighting, hints and completion. */
		variableValues?: boolean;
		/** Warn when two enabled rows have the same name (compared case-insensitively). */
		warnDuplicates?: boolean;
		/** Called after any change to the rows (edit, toggle or remove; adding a blank row changes nothing). */
		onchange?: () => void;
	} = $props();

	const inputClass = $derived(`flex-1 ${mono ? 'font-mono' : ''}`);
	const duplicates = $derived(warnDuplicates ? duplicateKeys(rows) : new Set<string>());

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
		{@const off = showEnabled && row.enabled === false}
		{@const duplicate = !off && duplicates.has(row.key.trim().toLowerCase())}
		<div class="space-y-1">
			<div class="flex items-center gap-2">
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
					aria-describedby={duplicate ? `dup-${row.id}` : undefined}
					value={row.key}
					oninput={(e) => edit(row, 'key', e.currentTarget.value)}
					class="{inputClass} {off ? 'opacity-50' : ''}"
				/>
				{#if variableValues}
					<VarField
						label={`${valuePlaceholder} ${i + 1}`}
						placeholder={valuePlaceholder}
						value={row.value}
						oninput={(v) => edit(row, 'value', v)}
						mono
						class="flex-1 {off ? 'opacity-50' : ''}"
					/>
				{:else}
					<Input
						placeholder={valuePlaceholder}
						aria-label={`${valuePlaceholder} ${i + 1}`}
						value={row.value}
						oninput={(e) => edit(row, 'value', e.currentTarget.value)}
						class="{inputClass} {off ? 'opacity-50' : ''}"
					/>
				{/if}
				<Button variant="outline" size="icon" onclick={() => remove(row.id)} aria-label={`Remove ${rowLabel} ${i + 1}`} title={`Remove ${rowLabel}`}>
					<Trash2 class="h-4 w-4" />
				</Button>
			</div>
			{#if duplicate}
				<p id={`dup-${row.id}`} class="flex items-center gap-1 text-xs text-warning" style={showEnabled ? 'margin-left: 1.75rem' : ''}>
					<TriangleAlert class="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
					Another {rowLabel} is also named "{row.key.trim()}" (names ignore case); only the last one is sent.
				</p>
			{/if}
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
