<script lang="ts">
	import type { Snippet } from 'svelte';
	import {
		clampRatio,
		DEFAULT_SPLIT_RATIO,
		percent,
		ratioAfterKey,
		ratioBounds,
		ratioFromPointer,
	} from '$lib/split';

	// Two panes stacked vertically with a draggable, keyboard-operable divider.
	let {
		ratio,
		oncommit,
		label,
		top,
		bottom,
	} = $props<{
		/** The top pane's share of the height (0..1). */
		ratio: number;
		/** Called when a drag or key press ends, with the new ratio (to persist it). */
		oncommit: (ratio: number) => void;
		/** Accessible name of the divider. */
		label: string;
		top: Snippet;
		bottom: Snippet;
	}>();

	const SEPARATOR_PX = 8;

	let container = $state<HTMLElement | null>(null);
	let height = $state(0);
	let dragging = $state(false);
	// While dragging the ratio is local; it is committed when the pointer is released.
	let live = $state<number | null>(null);

	const bounds = $derived(ratioBounds(height, SEPARATOR_PX));
	const effective = $derived(clampRatio(live ?? ratio, bounds));

	function onPointerDown(e: PointerEvent) {
		if (e.button !== 0) return;
		e.preventDefault();
		(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
		dragging = true;
		live = effective;
	}

	function onPointerMove(e: PointerEvent) {
		if (!dragging || !container) return;
		const rect = container.getBoundingClientRect();
		// the pointer sits on the middle of the divider
		const usable = rect.height - SEPARATOR_PX;
		live = clampRatio(ratioFromPointer(e.clientY - SEPARATOR_PX / 2, rect.top, usable), bounds);
	}

	function endDrag() {
		if (!dragging) return;
		dragging = false;
		if (live !== null) oncommit(live);
		live = null;
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.altKey || e.ctrlKey || e.metaKey) return;
		const next = ratioAfterKey(e.key, effective, bounds, e.shiftKey);
		if (next === null) return;
		e.preventDefault();
		oncommit(next);
	}
</script>

<div
	bind:this={container}
	bind:clientHeight={height}
	class="grid min-h-0 flex-1"
	style="grid-template-rows: minmax(0, {effective}fr) {SEPARATOR_PX}px minmax(0, {1 - effective}fr)"
>
	<div class="min-h-0 overflow-hidden">{@render top()}</div>
	<!-- A focusable separator is an interactive widget (the ARIA window splitter pattern). -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
	<div
		role="separator"
		aria-orientation="horizontal"
		aria-label={label}
		aria-valuenow={percent(effective)}
		aria-valuemin={percent(bounds.min)}
		aria-valuemax={percent(bounds.max)}
		tabindex="0"
		title="Drag to resize, or use the arrow keys (double-click to reset)"
		class="group relative flex cursor-row-resize touch-none items-center justify-center border-y bg-muted/40 outline-none hover:bg-accent focus-visible:bg-accent focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring {dragging ? 'bg-accent' : ''}"
		onpointerdown={onPointerDown}
		onpointermove={onPointerMove}
		onpointerup={endDrag}
		onpointercancel={endDrag}
		ondblclick={() => oncommit(DEFAULT_SPLIT_RATIO)}
		onkeydown={onKeydown}
	>
		<span class="h-1 w-10 rounded-full bg-muted-foreground/50 group-hover:bg-muted-foreground group-focus-visible:bg-foreground" aria-hidden="true"></span>
	</div>
	<div class="min-h-0 overflow-hidden">{@render bottom()}</div>
</div>
