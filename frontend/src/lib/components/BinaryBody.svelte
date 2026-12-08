<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Tabs, TabsList, TabsTrigger } from '$lib/components/ui/tabs';
	import Download from '@lucide/svelte/icons/download';
	import { hexDump, imagePreview } from '$lib/binary-view';
	import { btoaUtf8, formatBytes } from '$lib/format';
	import type { LastResult } from '$lib/response-state';

	type ResponseView = Extract<LastResult, { kind: 'response' }>;
	let { resp, onsave } = $props<{ resp: ResponseView; onsave: () => void }>();

	const isImage = $derived(resp.contentType.startsWith('image/'));
	let view = $state<'preview' | 'source'>('preview');
	let imageFailed = $state(false);

	// A new response starts on the preview again.
	$effect(() => {
		resp;
		view = 'preview';
		imageFailed = false;
	});

	const preview = $derived.by(() => {
		if (!isImage || view !== 'preview') return undefined;
		// SVG arrives as text: encode it only when it is actually previewed.
		const base64 = resp.isBinary ? resp.bodyBase64 : btoaUtf8(resp.body);
		return imagePreview(resp.contentType, base64, resp.sizeBytes, resp.truncated);
	});

	const hex = $derived(resp.isBinary && (!isImage || view === 'source') ? hexDump(resp.bodyBase64, resp.sizeBytes) : undefined);

	const panelClass = 'min-h-0 flex-1 overflow-auto rounded-md border bg-muted/30 p-3 font-mono text-xs leading-relaxed';
</script>

<div class="flex min-h-0 flex-1 flex-col gap-2">
	<div class="flex flex-wrap items-center gap-2">
		{#if isImage}
			<Tabs bind:value={view} class="gap-0">
				<TabsList class="h-7 w-fit">
					<TabsTrigger value="preview" class="px-3 text-xs">Preview</TabsTrigger>
					<TabsTrigger value="source" class="px-3 text-xs">{resp.isBinary ? 'Hex' : 'Source'}</TabsTrigger>
				</TabsList>
			</Tabs>
		{/if}
		<p class="text-xs text-muted-foreground">
			{resp.isBinary ? 'Binary content' : 'Image'}, {resp.sizeBytes.toLocaleString()} bytes{resp.contentType ? ` · ${resp.contentType}` : ''} — save to file for use elsewhere
		</p>
		<Button variant="outline" size="sm" class="ml-auto" onclick={onsave}>
			<Download class="h-3.5 w-3.5" /> Save to file
		</Button>
	</div>

	{#if preview}
		{#if preview.kind === 'image' && !imageFailed}
			<div class="flex min-h-0 flex-1 items-center justify-center overflow-auto rounded-md border bg-[repeating-conic-gradient(var(--muted)_0%_25%,transparent_0%_50%)] bg-[length:16px_16px] p-3">
				<img src={preview.src} alt="Response body preview" class="max-h-full max-w-full object-contain" onerror={() => (imageFailed = true)} />
			</div>
		{:else}
			<p class="rounded-md border-2 border-dashed p-6 text-center text-sm text-muted-foreground">
				{preview.kind === 'none' ? preview.reason : 'This image could not be displayed.'}
				Save it to a file to open it elsewhere.
			</p>
		{/if}
	{:else if hex}
		{#if hex.shown < hex.total}
			<p class="text-xs text-muted-foreground">Showing the first {formatBytes(hex.shown)} of {formatBytes(hex.total)}.</p>
		{/if}
		{#if hex.shown === 0}
			<p class="text-sm text-muted-foreground">The body is empty.</p>
		{:else}
			<pre class={panelClass} aria-label="Hex dump of the response body">{hex.text}</pre>
		{/if}
	{:else}
		<pre class={panelClass}>{resp.body}</pre>
	{/if}
</div>
