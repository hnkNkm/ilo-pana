<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Select, SelectContent, SelectItem, SelectTrigger } from '$lib/components/ui/select';
	import Plus from '@lucide/svelte/icons/plus';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import { defaultRule, fieldsAfterKindChange, findKind, kindLabel, placeholderFor } from '$lib/assertion-kinds';
	import { request } from '$lib/state/request.svelte';
	import { app } from '$lib/state/app.svelte';

	// Kinds come from the backend, so new kinds appear here without UI changes.
	const kinds = $derived(app.assertionKinds);

	function changeKind(rule: (typeof request.assertionRules)[number], kind: string) {
		rule.kind = kind;
		const { target, expected } = fieldsAfterKindChange(rule, findKind(kinds, kind));
		rule.target = target;
		rule.expected = expected;
	}
</script>

<p class="text-xs text-muted-foreground">Rules run against the response after each send.</p>
<div class="space-y-3">
	{#each request.assertionRules as rule (rule.id)}
		{@const info = findKind(kinds, rule.kind)}
		<div class="space-y-1">
			<div class="flex flex-wrap items-center gap-2">
				<Select type="single" value={rule.kind} onValueChange={(v) => typeof v === 'string' && changeKind(rule, v)}>
					<SelectTrigger class="w-52 text-sm" aria-label="Assertion kind">
						<span>{kindLabel(rule.kind)}</span>
					</SelectTrigger>
					<SelectContent>
						{#each kinds as k (k.kind)}
							<SelectItem value={k.kind}>{kindLabel(k.kind)}</SelectItem>
						{/each}
					</SelectContent>
				</Select>
				<Input placeholder="Name (optional)" aria-label="Assertion name" bind:value={rule.name} class="w-32 text-sm" />
				{#if info?.usesTarget ?? true}
					<Input
						placeholder={info ? placeholderFor(info.description, 'target') : 'Target'}
						aria-label="Assertion target"
						bind:value={rule.target}
						class="min-w-40 flex-1 font-mono text-sm"
					/>
				{/if}
				{#if info?.usesExpected ?? true}
					<Input
						placeholder={info ? placeholderFor(info.description, 'expected') : 'Expected'}
						aria-label="Expected value"
						bind:value={rule.expected}
						class="min-w-40 flex-1 font-mono text-sm"
					/>
				{/if}
				<Button variant="outline" size="icon" onclick={() => request.removeAssertionRule(rule.id)} aria-label="Remove assertion" title="Remove assertion">
					<Trash2 class="h-4 w-4" />
				</Button>
			</div>
			{#if info}
				<p class="text-xs text-muted-foreground">{info.description}</p>
			{:else if kinds.length > 0}
				<p class="text-xs text-warning">Unknown assertion kind "{rule.kind}"; pick one from the list.</p>
			{/if}
		</div>
	{/each}
</div>
<Button variant="outline" onclick={() => request.addAssertionRule(defaultRule(kinds))} disabled={kinds.length === 0} class="w-full">
	<Plus class="mr-2 h-4 w-4" />
	Add Assertion
</Button>
{#if kinds.length === 0}
	<p class="text-xs text-warning">Assertion kinds are not loaded yet.</p>
{/if}
