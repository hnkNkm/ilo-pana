<script lang="ts">
	import { tick } from 'svelte';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Search from '@lucide/svelte/icons/search';
	import X from '@lucide/svelte/icons/x';
	import { flattenJson, formatValue, searchEntries, visibleEntries, type TreeEntry } from '$lib/json-tree';
	import { defaultExpanded, positionOf, scrollTopToReveal, treeKey, windowRange } from '$lib/tree-nav';

	let { value }: { value: unknown } = $props();

	// Fixed row height: only the rows in view are rendered (see windowRange).
	const ROW_HEIGHT = 22;
	const iconButton =
		'rounded text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring';

	/** Containers the user opened or closed; the rest follow defaultExpanded. */
	let overrides = $state<Map<string, boolean>>(new Map());
	let searchInput = $state('');
	let matchIndex = $state(0);
	/** The tree's one tab stop (roving tabindex), by entry index. */
	let focusedIndex = $state(0);
	let scrollTop = $state(0);
	let viewportHeight = $state(400);
	let scroller = $state<HTMLElement | null>(null);

	const entries = $derived(flattenJson(value));
	const searching = $derived(searchInput.trim().length > 0);
	const search = $derived(searchEntries(entries, searchInput));
	const matchSet = $derived(new Set(search.matches));
	// Clamped on read, so nothing has to write matchIndex back when matches change.
	const currentMatch = $derived(search.matches.length ? Math.min(matchIndex, search.matches.length - 1) : -1);
	const currentMatchEntry = $derived(currentMatch >= 0 ? search.matches[currentMatch] : -1);

	// During a search only ancestors of matches stay open; otherwise the user's
	// choices apply, then the size-based default.
	function isExpanded(entry: TreeEntry): boolean {
		if (searching) return search.open.has(entry.index);
		return overrides.get(entry.id) ?? defaultExpanded(entry, entries.length);
	}

	const visible = $derived(visibleEntries(entries, isExpanded));
	const win = $derived(windowRange(visible.length, ROW_HEIGHT, scrollTop, viewportHeight));
	const rendered = $derived(visible.slice(win.start, win.end));
	// The focused row can disappear (a search or a collapse hid it): fall back to the first row.
	const focusedPos = $derived(Math.max(0, positionOf(visible, focusedIndex)));
	const focusedRendered = $derived(focusedPos >= win.start && focusedPos < win.end);

	// A new document starts over.
	$effect(() => {
		value;
		overrides = new Map();
		focusedIndex = 0;
		matchIndex = 0;
		if (scroller) scroller.scrollTop = 0;
	});

	function reveal(pos: number) {
		if (!scroller) return;
		const top = scrollTopToReveal(pos, ROW_HEIGHT, scroller.scrollTop, scroller.clientHeight);
		if (top !== scroller.scrollTop) {
			scroller.scrollTop = top;
			scrollTop = top;
		}
	}

	async function focusPos(pos: number) {
		focusedIndex = visible[pos].index;
		reveal(pos);
		await tick();
		scroller?.querySelector<HTMLElement>(`[data-index="${focusedIndex}"]`)?.focus({ preventScroll: true });
	}

	// The match being stepped through stays in view and becomes the tab stop.
	$effect(() => {
		if (currentMatchEntry < 0) return;
		const pos = positionOf(visible, currentMatchEntry);
		if (pos >= 0) reveal(pos);
	});

	function setExpanded(entry: TreeEntry, expanded: boolean) {
		if (entry.isLeaf || searching) return;
		const next = new Map(overrides);
		next.set(entry.id, expanded);
		overrides = next;
	}

	function onTreeKeydown(e: KeyboardEvent) {
		if (e.altKey || e.ctrlKey || e.metaKey) return;
		const item = (e.target as HTMLElement).closest<HTMLElement>('[role="treeitem"]');
		if (!item) return;
		const pos = positionOf(visible, Number(item.dataset.index));
		const result = treeKey(e.key, visible, pos, isExpanded);
		if (result.kind === 'none') return;
		e.preventDefault();
		if (result.kind === 'focus') void focusPos(result.pos);
		else setExpanded(visible[result.pos], result.kind === 'expand');
	}

	// Tabbing into the tree while its tab stop is scrolled out of the window.
	function onTreeFocus(e: FocusEvent) {
		if (e.target !== e.currentTarget || visible.length === 0) return;
		void focusPos(focusedPos);
	}

	function onRowClick(entry: TreeEntry) {
		focusedIndex = entry.index;
		setExpanded(entry, !isExpanded(entry));
	}

	function setSearch(text: string) {
		searchInput = text;
		matchIndex = 0;
	}

	function goToMatch(delta: number) {
		const n = search.matches.length;
		if (!n) return;
		matchIndex = (currentMatch + delta + n) % n;
		focusedIndex = search.matches[matchIndex];
	}

	function onSearchKeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'Enter') {
			e.preventDefault();
			goToMatch(e.shiftKey ? -1 : 1);
		} else if (e.key === 'Escape' && searchInput) {
			e.preventDefault();
			e.stopPropagation();
			setSearch('');
		}
	}

	function highlightClass(entry: TreeEntry): string {
		if (!searching) return '';
		// Not a tinted fill: a warning-coloured fill would not keep the syntax colours readable in the dark theme.
		if (entry.index === currentMatchEntry) return 'bg-accent shadow-[inset_3px_0_0_var(--warning)] ring-1 ring-inset ring-warning';
		if (matchSet.has(entry.index)) return 'bg-accent shadow-[inset_3px_0_0_var(--warning)]';
		return '';
	}

	function valueClass(entry: TreeEntry): string {
		if (!entry.isLeaf) return 'text-muted-foreground';
		if (typeof entry.value === 'string') return 'text-success';
		return entry.value === null ? 'text-muted-foreground' : 'text-warning';
	}

	function rowTitle(entry: TreeEntry): string | undefined {
		const text = formatValue(entry.value);
		return text.length > 60 ? text.slice(0, 500) : undefined;
	}
</script>

<div class="flex h-full flex-col">
	<div class="flex items-center gap-2 border-b px-3 py-1.5" role="search">
		<Search class="h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" />
		<input
			type="text"
			aria-label="Search keys and values"
			placeholder="Search keys & values"
			value={searchInput}
			oninput={(e) => setSearch(e.currentTarget.value)}
			onkeydown={onSearchKeydown}
			class="flex-1 rounded bg-transparent font-mono text-xs text-foreground outline-none placeholder:text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring"
		/>
		{#if searching}
			<span class="font-mono text-[10px] text-muted-foreground" role="status" aria-live="polite">
				{search.matches.length ? `${currentMatch + 1}/${search.matches.length}` : 'No matches'}
			</span>
			<button onclick={() => goToMatch(-1)} class={iconButton} title="Previous match (Shift+Enter)" aria-label="Previous match">
				<ChevronDown class="h-3.5 w-3.5 rotate-180" />
			</button>
			<button onclick={() => goToMatch(1)} class={iconButton} title="Next match (Enter)" aria-label="Next match">
				<ChevronDown class="h-3.5 w-3.5" />
			</button>
			<button onclick={() => setSearch('')} class={iconButton} title="Clear search (Esc)" aria-label="Clear search">
				<X class="h-3.5 w-3.5" />
			</button>
		{/if}
	</div>
	{#if entries.length === 0}
		<p class="p-3 text-xs text-muted-foreground">(empty)</p>
	{:else}
		<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
		<div
			bind:this={scroller}
			bind:clientHeight={viewportHeight}
			onscroll={(e) => (scrollTop = e.currentTarget.scrollTop)}
			onkeydown={onTreeKeydown}
			onfocus={onTreeFocus}
			role="tree"
			aria-label="JSON response"
			tabindex={focusedRendered ? -1 : 0}
			class="flex-1 overflow-auto p-2 font-mono text-[12px] outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
		>
			<div style="height: {win.totalHeight}px; position: relative">
				<div style="transform: translateY({win.offsetTop}px)">
					{#each rendered as entry (entry.id)}
						{@const open = isExpanded(entry)}
						{@const current = entry.index === visible[focusedPos]?.index}
						<!-- Keys are handled once, on the tree (onTreeKeydown). -->
						<!-- svelte-ignore a11y_click_events_have_key_events -->
						<div
							role="treeitem"
							data-index={entry.index}
							aria-level={entry.depth + 1}
							aria-posinset={entry.setPos}
							aria-setsize={entry.setSize}
							aria-expanded={entry.isLeaf ? undefined : open}
							aria-selected={current}
							tabindex={current ? 0 : -1}
							onclick={() => onRowClick(entry)}
							title={rowTitle(entry)}
							class="flex items-center gap-1 overflow-hidden whitespace-nowrap rounded px-1 outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring {entry.isLeaf ? 'cursor-default' : 'cursor-pointer'} {highlightClass(entry)}"
							style="height: {ROW_HEIGHT}px; padding-left: {entry.depth * 16 + 4}px"
						>
							<span class="w-4 shrink-0 text-muted-foreground" aria-hidden="true">
								{#if !entry.isLeaf}
									{#if open}<ChevronDown class="h-3.5 w-3.5" />{:else}<ChevronRight class="h-3.5 w-3.5" />{/if}
								{/if}
							</span>
							{#if entry.hasKey}
								<span class="text-info">{entry.key === '' ? '""' : entry.key}</span>
								<span class="text-muted-foreground" aria-hidden="true">:</span>
							{/if}
							<span class="overflow-hidden text-ellipsis {valueClass(entry)}">{formatValue(entry.value)}</span>
						</div>
					{/each}
				</div>
			</div>
		</div>
	{/if}
</div>
