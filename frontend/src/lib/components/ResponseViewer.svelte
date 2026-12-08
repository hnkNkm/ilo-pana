<script lang="ts">
	import { Tabs, TabsContent, TabsList, TabsTrigger } from '$lib/components/ui/tabs';
	import { Alert, AlertDescription } from '$lib/components/ui/alert';
	import { Button } from '$lib/components/ui/button';
	import Copy from '@lucide/svelte/icons/copy';
	import Download from '@lucide/svelte/icons/download';
	import JsonTree from '$lib/components/JsonTree.svelte';
	import { extractErrorMessage, formatBytes, formatJson, getStatusColor, utf8ByteLength } from '$lib/format';
	import { notify } from '$lib/notify';
	import { displayBody, downloadInfo, type LastResult } from '$lib/response-state';
	import type { AssertionResult } from '$lib/app-client';

	let { result } = $props<{ result: LastResult }>();

	const resp = $derived(result.kind === 'response' ? result : null);
	// Raw body: copy, download and size use this, never the placeholder.
	const response = $derived(resp?.body ?? '');
	const assertionResults = $derived<AssertionResult[]>(resp?.assertionResults ?? []);

	let responseViewMode = $state<'raw' | 'pretty' | 'tree'>('pretty');

	const parsedResponse = $derived.by(() => {
		try {
			return JSON.parse(response);
		} catch {
			return null;
		}
	});
	const responseIsJson = $derived(parsedResponse !== null);
	const assertionPassedCount = $derived(assertionResults.filter((r: AssertionResult) => r.passed).length);

	async function copyResponse() {
		try {
			await navigator.clipboard.writeText(response);
			notify.success('Response body copied to clipboard');
		} catch (e) {
			notify.error(extractErrorMessage(e));
		}
	}

	function downloadResponse() {
		const { extension, mime } = downloadInfo(resp?.contentType ?? '');
		const blob = new Blob([response], { type: mime });
		const url = URL.createObjectURL(blob);
		const a = document.createElement('a');
		a.href = url;
		a.download = `response-${Date.now()}.${extension}`;
		document.body.appendChild(a);
		a.click();
		document.body.removeChild(a);
		URL.revokeObjectURL(url);
	}

	const panelClass = 'min-h-0 flex-1 overflow-auto rounded-md border bg-muted/30 p-3 font-mono text-xs leading-relaxed';
</script>

<section class="flex h-full min-h-0 flex-col p-3" aria-label="Response">
	{#if result.kind === 'error'}
		<Alert variant="destructive">
			<AlertDescription>{result.message}</AlertDescription>
		</Alert>
	{:else if result.kind === 'cancelled'}
		<div class="flex flex-1 items-center justify-center rounded-md border-2 border-dashed">
			<div class="text-center">
				<p class="font-medium">Cancelled</p>
				<p class="mt-1 text-sm text-muted-foreground">The request was cancelled before a response arrived.</p>
			</div>
		</div>
	{:else if resp}
		<div class="mb-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
			<span class={`rounded px-2 py-0.5 text-xs ${resp.statusCode ? getStatusColor(resp.statusCode) : 'bg-muted text-muted-foreground'}`}>
				{resp.statusCode || 'N/A'}
			</span>
			<span class="text-muted-foreground">{resp.elapsedMs} ms</span>
			<span class="text-muted-foreground">{formatBytes(utf8ByteLength(resp.body))}</span>
			{#if resp.contentType}
				<span class="font-mono text-xs text-muted-foreground">{resp.contentType}</span>
			{/if}
			<div class="ml-auto flex items-center gap-1">
				<Button variant="ghost" size="icon" onclick={copyResponse} aria-label="Copy response body" title="Copy response body to clipboard">
					<Copy class="h-4 w-4" />
				</Button>
				<Button variant="ghost" size="icon" onclick={downloadResponse} aria-label="Download response body" title="Download response body">
					<Download class="h-4 w-4" />
				</Button>
			</div>
		</div>

		<Tabs value="body" class="min-h-0 flex-1 gap-0">
			<TabsList class="grid w-full grid-cols-3">
				<TabsTrigger value="body">Body</TabsTrigger>
				<TabsTrigger value="headers">Headers</TabsTrigger>
				<TabsTrigger value="assertions">
					Assertions
					{#if assertionResults.length > 0}
						<span
							class="ml-1 rounded-full px-1.5 text-[10px] font-semibold {assertionPassedCount === assertionResults.length ? 'bg-success text-success-foreground' : 'bg-destructive text-destructive-foreground'}"
							aria-label={`${assertionPassedCount} of ${assertionResults.length} assertions passed`}
						>{assertionPassedCount}/{assertionResults.length}</span>
					{/if}
				</TabsTrigger>
			</TabsList>

			<TabsContent value="body" class="mt-2 min-h-0 flex-1 flex-col gap-2 data-[state=active]:flex">
				{#if responseIsJson}
					<Tabs bind:value={responseViewMode} class="gap-0">
						<TabsList class="h-7 w-fit">
							<TabsTrigger value="raw" class="px-3 text-xs">Raw</TabsTrigger>
							<TabsTrigger value="pretty" class="px-3 text-xs">Pretty</TabsTrigger>
							<TabsTrigger value="tree" class="px-3 text-xs">Tree</TabsTrigger>
						</TabsList>
					</Tabs>
				{/if}
				{#if responseIsJson && responseViewMode === 'tree'}
					<div class="min-h-0 flex-1 overflow-hidden rounded-md border bg-muted/30">
						<JsonTree value={parsedResponse} />
					</div>
				{:else if responseIsJson && responseViewMode === 'raw'}
					<pre class={panelClass}>{response}</pre>
				{:else}
					<pre class={panelClass}>{@html formatJson(displayBody(response))}</pre>
				{/if}
			</TabsContent>

			<TabsContent value="headers" class="mt-2 min-h-0 flex-1 flex-col data-[state=active]:flex">
				<pre class={panelClass}>{resp.headers}</pre>
			</TabsContent>

			<TabsContent value="assertions" class="mt-2 min-h-0 flex-1 overflow-auto">
				{#if assertionResults.length > 0}
					<p class="mb-2 text-xs font-medium {assertionPassedCount === assertionResults.length ? 'text-success' : 'text-destructive'}">
						{assertionPassedCount}/{assertionResults.length} passed
					</p>
					<ul class="space-y-2">
						{#each assertionResults as r, i (`${i}:${r.rule.kind}`)}
							<li class="flex items-start gap-2 rounded-md border px-3 py-2 font-mono text-sm {r.passed ? 'text-success' : 'text-destructive'}">
								<span class="font-semibold">{r.passed ? 'PASS' : 'FAIL'}</span>
								<span class="flex-1">{r.rule.name ? `${r.rule.name}: ` : ''}{r.message}</span>
							</li>
						{/each}
					</ul>
				{:else}
					<p class="text-sm text-muted-foreground">No assertions configured. Add rules in the Assertions request tab.</p>
				{/if}
			</TabsContent>
		</Tabs>
	{:else}
		<div class="flex flex-1 items-center justify-center rounded-md border-2 border-dashed">
			<div class="text-center">
				<p class="font-medium">No response yet</p>
				<p class="mt-1 text-sm text-muted-foreground">Send a request to see the result</p>
			</div>
		</div>
	{/if}
</section>
