<script lang="ts">
	import { Tabs, TabsList, TabsTrigger } from '$lib/components/ui/tabs';
	import BinaryBody from '$lib/components/BinaryBody.svelte';
	import BodySearchBar from '$lib/components/BodySearchBar.svelte';
	import JsonTree from '$lib/components/JsonTree.svelte';
	import VirtualText from '$lib/components/VirtualText.svelte';
	import { findMatches, highlightSegments, matchSummary, stepMatch, type SearchResult } from '$lib/body-search';
	import { formatBytes } from '$lib/format';
	import { formatJsonText, hasLossyNumbers, looksLikeJson } from '$lib/json-format';
	import { displayBody, type LastResult } from '$lib/response-state';
	import { LARGE_TEXT_LIMIT } from '$lib/text-rows';

	type ResponseView = Extract<LastResult, { kind: 'response' }>;
	let {
		resp,
		searchOpen = $bindable(false),
		focusTick = 0,
		onsave,
	} = $props<{ resp: ResponseView; searchOpen?: boolean; focusTick?: number; onsave: () => void }>();

	const NO_MATCHES: SearchResult = { starts: [], length: 0, capped: false };

	let mode = $state<'raw' | 'pretty' | 'tree'>('pretty');
	let query = $state('');
	let caseSensitive = $state(false);
	let current = $state(0);

	const isImage = $derived(resp.contentType.startsWith('image/'));
	// Only a cheap sniff runs up front; scanning/parsing happens lazily for the active view.
	const jsonish = $derived(!resp.isBinary && !isImage && !resp.truncated && looksLikeJson(resp.contentType, resp.body));
	// Above LARGE_TEXT_LIMIT bodies render in a windowed view without syntax colours.
	const highlight = $derived(resp.body.length <= LARGE_TEXT_LIMIT);
	const textView = $derived(!resp.isBinary && !isImage);
	const searching = $derived(searchOpen && textView && query !== '' && !(jsonish && mode === 'tree'));

	const pretty = $derived.by(() => {
		if (!jsonish || mode !== 'pretty') return undefined;
		return formatJsonText(resp.body, { mode: highlight && !searching ? 'html' : 'text' });
	});

	const tree = $derived.by(() => {
		if (!jsonish || mode !== 'tree') return undefined;
		try {
			return { ok: true as const, value: JSON.parse(resp.body) as unknown, lossy: hasLossyNumbers(resp.body) };
		} catch {
			return { ok: false as const };
		}
	});

	// The text the search runs over is the text on screen.
	const shownText = $derived(jsonish && mode === 'pretty' && pretty != null ? pretty : resp.body);
	const result = $derived(searching ? findMatches(shownText, query, caseSensitive) : NO_MATCHES);
	const segments = $derived(searching && shownText.length <= LARGE_TEXT_LIMIT ? highlightSegments(shownText, result) : []);
	const position = $derived(Math.min(current, Math.max(0, result.starts.length - 1)));

	let panel = $state<HTMLElement | null>(null);

	// A new query, new body or other view starts at the first match.
	$effect(() => {
		query;
		caseSensitive;
		resp;
		mode;
		current = 0;
	});

	$effect(() => {
		position;
		segments;
		panel?.querySelector('mark[data-current]')?.scrollIntoView({ block: 'center' });
	});

	function step(delta: 1 | -1) {
		current = stepMatch(position, delta, result.starts.length);
	}

	const summary = $derived(
		!textView ? 'Search works on text bodies.' : jsonish && mode === 'tree' ? 'Use Raw or Pretty to search.' : matchSummary(position, result, query)
	);

	const panelClass = 'min-h-0 flex-1 overflow-auto rounded-md border bg-muted/30 p-3 font-mono text-xs leading-relaxed';
</script>

{#snippet text(content: string)}
	{#if content.length > LARGE_TEXT_LIMIT}
		<VirtualText text={content} {result} current={searching ? position : -1} label="Response body" />
	{:else if searching}
		<pre class={panelClass} bind:this={panel}>{#each segments as seg, i (i)}{#if seg.match >= 0}<mark
						class="rounded-sm text-foreground {seg.match === position ? 'bg-warning text-warning-foreground' : 'bg-warning/25'}"
						data-current={seg.match === position ? '' : undefined}>{seg.text}</mark>{:else}{seg.text}{/if}{/each}</pre>
	{:else}
		<pre class={panelClass}>{content}</pre>
	{/if}
{/snippet}

<div class="flex min-h-0 flex-1 flex-col gap-2">
	{#if searchOpen}
		<BodySearchBar bind:query bind:caseSensitive {summary} disabled={!textView || (jsonish && mode === 'tree')} {focusTick} onstep={step} onclose={() => (searchOpen = false)} />
	{/if}

	{#if resp.truncated}
		<p class="rounded-md border border-warning px-3 py-1.5 text-xs text-warning" role="status">
			Response truncated: showing the first {formatBytes(resp.sizeBytes)} of the body. Formatting is unavailable for truncated bodies.
		</p>
	{/if}

	{#if resp.isBinary || isImage}
		<BinaryBody {resp} {onsave} />
	{:else}
		{#if jsonish}
			<Tabs bind:value={mode} class="gap-0">
				<TabsList class="h-7 w-fit">
					<TabsTrigger value="raw" class="px-3 text-xs">Raw</TabsTrigger>
					<TabsTrigger value="pretty" class="px-3 text-xs">Pretty</TabsTrigger>
					<TabsTrigger value="tree" class="px-3 text-xs">Tree</TabsTrigger>
				</TabsList>
			</Tabs>
		{/if}

		{#if jsonish && mode === 'tree'}
			{#if tree?.ok}
				{#if tree.lossy}
					<p class="text-xs text-warning" role="status">Numbers here are parsed as JavaScript numbers; some integers in this body are too large and are shown rounded. Raw and Pretty show them exactly.</p>
				{/if}
				<div class="min-h-0 flex-1 overflow-hidden rounded-md border bg-muted/30">
					<JsonTree value={tree.value} />
				</div>
			{:else}
				<p class="text-xs text-muted-foreground">This body is not valid JSON, so there is no tree.</p>
				{@render text(resp.body)}
			{/if}
		{:else if jsonish && mode === 'pretty'}
			{#if pretty === null}
				<p class="text-xs text-muted-foreground">Not valid JSON; showing the text as received.</p>
				{@render text(resp.body)}
			{:else if highlight && !searching}
				<!-- formatJsonText escapes every token; its spans are the only markup -->
				<pre class={panelClass}>{@html pretty}</pre>
			{:else}
				{@render text(pretty ?? '')}
			{/if}
		{:else if resp.body === ''}
			<pre class="{panelClass} text-muted-foreground">{displayBody('')}</pre>
		{:else}
			{@render text(resp.body)}
		{/if}
	{/if}
</div>
