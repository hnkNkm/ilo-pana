<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import ChevronUp from '@lucide/svelte/icons/chevron-up';
	import X from '@lucide/svelte/icons/x';

	let {
		query = $bindable(''),
		caseSensitive = $bindable(false),
		summary,
		disabled = false,
		focusTick,
		onstep,
		onclose,
	} = $props<{
		query?: string;
		caseSensitive?: boolean;
		summary: string;
		/** The current view cannot be searched (e.g. the tree). */
		disabled?: boolean;
		/** Changes whenever the input should be (re)focused. */
		focusTick: number;
		onstep: (delta: 1 | -1) => void;
		onclose: () => void;
	}>();

	let input = $state<HTMLInputElement | null>(null);

	$effect(() => {
		focusTick;
		input?.focus();
		input?.select();
	});

	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'Enter') {
			e.preventDefault();
			onstep(e.shiftKey ? -1 : 1);
		} else if (e.key === 'Escape') {
			e.preventDefault();
			e.stopPropagation();
			onclose();
		}
	}
</script>

<div class="flex items-center gap-1.5" role="search" aria-label="Search in the response body">
	<Input
		bind:ref={input}
		bind:value={query}
		{onkeydown}
		{disabled}
		type="search"
		placeholder="Find in body"
		aria-label="Find in body"
		class="h-8 max-w-64 text-xs"
	/>
	<Button
		variant={caseSensitive ? 'secondary' : 'ghost'}
		size="sm"
		class="h-8 px-2 font-mono text-xs"
		onclick={() => (caseSensitive = !caseSensitive)}
		aria-pressed={caseSensitive}
		aria-label="Match case"
		title="Match case"
		{disabled}
	>Aa</Button>
	<Button variant="ghost" size="icon" class="h-8 w-8" onclick={() => onstep(-1)} aria-label="Previous match" title="Previous match (Shift+Enter)" {disabled}>
		<ChevronUp class="h-4 w-4" />
	</Button>
	<Button variant="ghost" size="icon" class="h-8 w-8" onclick={() => onstep(1)} aria-label="Next match" title="Next match (Enter)" {disabled}>
		<ChevronDown class="h-4 w-4" />
	</Button>
	<span class="min-w-16 text-xs text-muted-foreground" role="status" aria-live="polite">{summary}</span>
	<Button variant="ghost" size="icon" class="ml-auto h-8 w-8" onclick={onclose} aria-label="Close search" title="Close (Esc)">
		<X class="h-4 w-4" />
	</Button>
</div>
