<script lang="ts">
	import { Tabs, TabsList, TabsTrigger } from '$lib/components/ui/tabs';
	import JsonTree from '$lib/components/JsonTree.svelte';
	import { formatBytes } from '$lib/format';
	import { formatJsonText, hasLossyNumbers, looksLikeJson } from '$lib/json-format';
	import { displayBody, type LastResult } from '$lib/response-state';

	type ResponseView = Extract<LastResult, { kind: 'response' }>;
	let { resp } = $props<{ resp: ResponseView }>();

	// Above this size the pretty view skips syntax highlighting (fewer DOM nodes).
	const HIGHLIGHT_LIMIT = 1_000_000;

	let mode = $state<'raw' | 'pretty' | 'tree'>('pretty');

	// Only a cheap sniff runs up front; scanning/parsing happens lazily for the active view.
	const jsonish = $derived(!resp.isBinary && !resp.truncated && looksLikeJson(resp.contentType, resp.body));
	const highlight = $derived(resp.body.length <= HIGHLIGHT_LIMIT);

	const pretty = $derived.by(() => {
		if (!jsonish || mode !== 'pretty') return undefined;
		return formatJsonText(resp.body, { mode: highlight ? 'html' : 'text' });
	});

	const tree = $derived.by(() => {
		if (!jsonish || mode !== 'tree') return undefined;
		try {
			return { ok: true as const, value: JSON.parse(resp.body) as unknown, lossy: hasLossyNumbers(resp.body) };
		} catch {
			return { ok: false as const };
		}
	});

	const panelClass = 'min-h-0 flex-1 overflow-auto rounded-md border bg-muted/30 p-3 font-mono text-xs leading-relaxed';
</script>

<div class="flex min-h-0 flex-1 flex-col gap-2">
	{#if resp.truncated}
		<p class="rounded-md border border-warning px-3 py-1.5 text-xs text-warning" role="status">
			Response truncated: showing the first {formatBytes(resp.sizeBytes)} of the body. Formatting is unavailable for truncated bodies.
		</p>
	{/if}

	{#if resp.isBinary}
		<div class="flex flex-1 items-center justify-center rounded-md border-2 border-dashed p-6 text-center">
			<div>
				<p class="font-medium">Binary content</p>
				<p class="mt-1 text-sm text-muted-foreground">
					{formatBytes(resp.sizeBytes)}{resp.contentType ? ` · ${resp.contentType}` : ''}
				</p>
			</div>
		</div>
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
				<pre class={panelClass}>{resp.body}</pre>
			{/if}
		{:else if jsonish && mode === 'pretty'}
			{#if pretty === null}
				<p class="text-xs text-muted-foreground">Not valid JSON; showing the text as received.</p>
				<pre class={panelClass}>{resp.body}</pre>
			{:else if highlight}
				<!-- formatJsonText escapes every token; its spans are the only markup -->
				<pre class={panelClass}>{@html pretty}</pre>
			{:else}
				<pre class={panelClass}>{pretty}</pre>
			{/if}
		{:else if resp.body === ''}
			<pre class="{panelClass} text-muted-foreground">{displayBody('')}</pre>
		{:else}
			<pre class={panelClass}>{resp.body}</pre>
		{/if}
	{/if}
</div>
