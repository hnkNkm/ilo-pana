<script lang="ts">
	import type { SearchResult } from '$lib/body-search';
	import { buildRows, rowOfOffset, rowSegments } from '$lib/text-rows';
	import { windowRange } from '$lib/tree-nav';

	let { text, result, current = -1, label } = $props<{
		text: string;
		/** Search matches to highlight (none: an empty result). */
		result: SearchResult;
		/** Index of the match to bring into view, or -1. */
		current?: number;
		label: string;
	}>();

	// Only the rows in view are rendered, so a 10 MB body stays responsive.
	const ROW_HEIGHT = 18;

	let scrollTop = $state(0);
	let viewportHeight = $state(400);
	let scroller = $state<HTMLElement | null>(null);

	const rows = $derived(buildRows(text));
	const win = $derived(windowRange(rows.starts.length, ROW_HEIGHT, scrollTop, viewportHeight, 6));
	const visibleRows = $derived(Array.from({ length: win.end - win.start }, (_, i) => win.start + i));

	// A new text starts at the top.
	$effect(() => {
		text;
		if (scroller) scroller.scrollTop = 0;
		scrollTop = 0;
	});

	// Bring the current match to the middle of the view.
	$effect(() => {
		if (current < 0 || current >= result.starts.length || !scroller) return;
		const row = rowOfOffset(rows, result.starts[current]);
		const top = Math.max(0, row * ROW_HEIGHT - scroller.clientHeight / 2);
		scroller.scrollTop = top;
		scrollTop = top;
	});
</script>

<!-- A scrollable region must be focusable so the keyboard can scroll it. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<div
	bind:this={scroller}
	bind:clientHeight={viewportHeight}
	onscroll={(e) => (scrollTop = e.currentTarget.scrollTop)}
	role="region"
	aria-label={label}
	tabindex="0"
	class="min-h-0 flex-1 overflow-auto rounded-md border bg-muted/30 p-3 font-mono text-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
>
	<div style="height: {win.totalHeight}px; position: relative">
		<div style="transform: translateY({win.offsetTop}px)">
			{#each visibleRows as row (row)}
				<div class="whitespace-pre" style="height: {ROW_HEIGHT}px; line-height: {ROW_HEIGHT}px">{#each rowSegments(text, rows, row, result) as seg, i (i)}{#if seg.match >= 0}<mark
								class="rounded-sm text-foreground {seg.match === current ? 'bg-warning text-warning-foreground' : 'bg-warning/25'}">{seg.text}</mark>{:else}{seg.text}{/if}{/each}</div>
			{/each}
		</div>
	</div>
</div>
