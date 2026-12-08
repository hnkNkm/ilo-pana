<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Select, SelectContent, SelectItem, SelectTrigger } from '$lib/components/ui/select';
	import Plus from '@lucide/svelte/icons/plus';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import { request } from '$lib/state/request.svelte';

	const kindLabels: Record<string, string> = {
		status_equals: 'Status equals',
		status_range: 'Status in range (2xx)',
		body_contains: 'Body contains',
		body_not_contains: 'Body not contains',
		json_path_exists: 'JSON path exists',
		json_path_equals: 'JSON path equals',
		json_path_contains: 'JSON path contains',
	};

	function ruleNeedsExpected(kind: string): boolean {
		return kind === 'json_path_equals' || kind === 'json_path_contains';
	}

	function targetPlaceholder(kind: string): string {
		if (kind === 'status_equals' || kind === 'status_range') return 'e.g. 200, 2xx, 200-299';
		if (kind.startsWith('json_path')) return 'e.g. data.items[0].name';
		return 'e.g. hello world';
	}
</script>

<p class="text-xs text-slate-500 dark:text-slate-400">
	Rules run against the response after each send. JSON paths use dot notation, e.g. data.items[0].name.
</p>
{#if request.assertionError}
	<p class="text-xs text-red-600 dark:text-red-400">{request.assertionError}</p>
{/if}
<div class="space-y-2">
	{#each request.assertionRules as rule (rule.id)}
		<div class="flex flex-wrap gap-2 items-center">
			<Select type="single" bind:value={rule.kind}>
				<SelectTrigger class="w-44 text-sm">
					<span>{kindLabels[rule.kind] ?? rule.kind}</span>
				</SelectTrigger>
				<SelectContent>
					{#each Object.entries(kindLabels) as [kind, label] (kind)}
						<SelectItem value={kind}>{label}</SelectItem>
					{/each}
				</SelectContent>
			</Select>
			<Input placeholder="Name (optional)" aria-label="Assertion name" bind:value={rule.name} class="w-32 text-sm" />
			<Input
				placeholder={targetPlaceholder(rule.kind)}
				aria-label="Assertion target"
				bind:value={rule.target}
				class="flex-1 min-w-40 text-sm font-mono"
			/>
			{#if ruleNeedsExpected(rule.kind)}
				<Input
					placeholder="Expected value"
					aria-label="Expected value"
					bind:value={rule.expected}
					class="flex-1 min-w-40 text-sm font-mono"
				/>
			{/if}
			<Button variant="outline" size="icon" onclick={() => request.removeAssertionRule(rule.id)} aria-label="Remove assertion" title="Remove assertion">
				<Trash2 class="h-4 w-4" />
			</Button>
		</div>
	{/each}
</div>
<Button variant="outline" onclick={() => request.addAssertionRule()} class="w-full">
	<Plus class="mr-2 h-4 w-4" />
	Add Assertion
</Button>
