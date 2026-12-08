<script lang="ts">
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import Search from '@lucide/svelte/icons/search';
	import X from '@lucide/svelte/icons/x';
	import { flattenJson, formatValue, searchEntries, visibleEntries, type TreeEntry } from '$lib/json-tree';

	let { value }: { value: unknown } = $props();

	let collapsed = $state<Set<string>>(new Set());
	let searchInput = $state('');
	let matchIndex = $state(0);

	const entries = $derived(flattenJson(value));
	const searching = $derived(searchInput.trim().length > 0);
	const search = $derived(searchEntries(entries, searchInput));
	const matchSet = $derived(new Set(search.matches));
	// Clamped on read, so nothing has to write matchIndex back when matches change.
	const currentMatch = $derived(search.matches.length ? Math.min(matchIndex, search.matches.length - 1) : -1);
	const currentMatchEntry = $derived(currentMatch >= 0 ? search.matches[currentMatch] : -1);

	// During a search only ancestors of matches stay open; otherwise the user's
	// collapse state applies.
	function isExpanded(entry: TreeEntry): boolean {
		return searching ? search.open.has(entry.index) : !collapsed.has(entry.id);
	}

	const visible = $derived(visibleEntries(entries, isExpanded));

	$effect(() => {
		if (currentMatchEntry < 0) return;
		document.getElementById('json-tree-current-match')?.scrollIntoView({ block: 'nearest' });
	});

	function setSearch(text: string) {
		searchInput = text;
		matchIndex = 0;
	}

	function toggle(entry: TreeEntry) {
		if (entry.isLeaf) return;
		const next = new Set(collapsed);
		if (next.has(entry.id)) {
			next.delete(entry.id);
		} else {
			next.add(entry.id);
		}
		collapsed = next;
	}

	function goToMatch(delta: number) {
		const n = search.matches.length;
		if (!n) return;
		matchIndex = (currentMatch + delta + n) % n;
	}

	function highlightClass(entry: TreeEntry): string {
		if (!searching) return '';
		if (entry.index === currentMatchEntry) return 'bg-warning/30';
		if (matchSet.has(entry.index)) return 'bg-warning/10';
		return '';
	}
</script>

<div class="flex flex-col h-full">
	<div class="flex items-center gap-2 border-b px-3 py-1.5">
		<Search class="h-3.5 w-3.5 text-muted-foreground" />
		<input
			type="text"
			placeholder="Search keys & values"
			value={searchInput}
			oninput={(e) => setSearch(e.currentTarget.value)}
			class="flex-1 bg-transparent text-xs font-mono text-foreground placeholder:text-muted-foreground outline-none"
		/>
		{#if searching}
			<span class="text-[10px] font-mono text-muted-foreground">
				{search.matches.length ? `${currentMatch + 1}/${search.matches.length}` : '0/0'}
			</span>
			<button onclick={() => goToMatch(-1)} class="text-muted-foreground hover:text-foreground" title="Previous match">
				<ChevronDown class="h-3.5 w-3.5 rotate-180" />
			</button>
			<button onclick={() => goToMatch(1)} class="text-muted-foreground hover:text-foreground" title="Next match">
				<ChevronDown class="h-3.5 w-3.5" />
			</button>
			<button onclick={() => setSearch('')} class="text-muted-foreground hover:text-foreground" title="Clear search">
				<X class="h-3.5 w-3.5" />
			</button>
		{/if}
	</div>
	<div class="flex-1 overflow-auto p-2 font-mono text-[12px] leading-[1.5]">
		{#if entries.length === 0}
			<p class="p-3 text-xs text-muted-foreground">(empty)</p>
		{:else}
			{#each visible as entry (entry.id)}
				<button
					id={entry.index === currentMatchEntry ? 'json-tree-current-match' : undefined}
					onclick={() => toggle(entry)}
					class="flex w-full items-center gap-1 rounded px-1 text-left hover:bg-accent {entry.isLeaf ? 'cursor-default' : 'cursor-pointer'} {highlightClass(entry)}"
					style="padding-left: {entry.depth * 16 + 4}px"
				>
					<span class="w-4 shrink-0 text-muted-foreground">
						{#if !entry.isLeaf}
							{#if isExpanded(entry)}
								<ChevronDown class="h-3.5 w-3.5" />
							{:else}
								<ChevronRight class="h-3.5 w-3.5" />
							{/if}
						{/if}
					</span>
					{#if entry.hasKey}
						<span class="text-info">{entry.key === '' ? '""' : entry.key}</span>
						<span class="text-muted-foreground">:</span>
					{/if}
					<span
						class={entry.isLeaf
							? typeof entry.value === 'string'
								? 'text-success'
								: entry.value === null
									? 'text-muted-foreground'
									: 'text-warning'
							: 'text-muted-foreground'}
					>{formatValue(entry.value)}</span>
				</button>
			{/each}
		{/if}
	</div>
</div>
