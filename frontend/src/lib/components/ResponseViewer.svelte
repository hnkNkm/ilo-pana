<script lang="ts">
	import { Tabs, TabsContent, TabsList, TabsTrigger } from '$lib/components/ui/tabs';
	import { Alert, AlertDescription } from '$lib/components/ui/alert';
	import { Button } from '$lib/components/ui/button';
	import Copy from '@lucide/svelte/icons/copy';
	import Download from '@lucide/svelte/icons/download';
	import CookiesPanel from '$lib/components/CookiesPanel.svelte';
	import HeadersTable from '$lib/components/HeadersTable.svelte';
	import RequestPanel from '$lib/components/RequestPanel.svelte';
	import ResponseBody from '$lib/components/ResponseBody.svelte';
	import TimingPanel from '$lib/components/TimingPanel.svelte';
	import { extractErrorMessage, formatBytes, getStatusColor } from '$lib/format';
	import { notify } from '$lib/notify';
	import { downloadInfo, type LastResult } from '$lib/response-state';
	import { writeClipboard, type AssertionResult } from '$lib/app-client';
	import { app } from '$lib/state/app.svelte';

	let { result } = $props<{ result: LastResult }>();

	const resp = $derived(result.kind === 'response' ? result : null);
	const assertionResults = $derived<AssertionResult[]>(resp?.assertionResults ?? []);
	const assertionPassedCount = $derived(assertionResults.filter((r: AssertionResult) => r.passed).length);

	async function copyResponse() {
		if (!resp) return;
		try {
			await writeClipboard(resp.body);
			notify.success('Response body copied to clipboard');
		} catch (e) {
			notify.error(extractErrorMessage(e));
		}
	}

	function downloadResponse() {
		if (!resp) return;
		const { extension } = downloadInfo(resp.contentType);
		void app.saveResponse(resp.body, `response-${Date.now()}.${extension}`);
	}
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
				{resp.status || resp.statusCode || 'N/A'}
			</span>
			<span class="text-muted-foreground">{resp.elapsedMs} ms</span>
			<span class="text-muted-foreground">{formatBytes(resp.sizeBytes)}{resp.truncated ? '+' : ''}</span>
			{#if resp.contentType}
				<span class="font-mono text-xs text-muted-foreground">{resp.contentType}</span>
			{/if}
			{#if resp.proto}
				<span class="font-mono text-xs text-muted-foreground">{resp.proto}</span>
			{/if}
			{#if !resp.isBinary}
				<div class="ml-auto flex items-center gap-1">
					<Button variant="ghost" size="icon" onclick={copyResponse} aria-label="Copy response body" title="Copy response body to clipboard">
						<Copy class="h-4 w-4" />
					</Button>
					<Button variant="ghost" size="icon" onclick={downloadResponse} aria-label="Save response body to a file" title="Save response body to a file">
						<Download class="h-4 w-4" />
					</Button>
				</div>
			{/if}
		</div>
		{#if resp.warning}
			<p class="mb-2 text-xs text-warning" role="status">{resp.warning}</p>
		{/if}

		<Tabs value="body" class="min-h-0 flex-1 gap-0">
			<TabsList class="grid w-full grid-cols-6">
				<TabsTrigger value="body">Body</TabsTrigger>
				<TabsTrigger value="headers">
					Headers
					<span class="ml-1 rounded-full bg-primary px-1.5 text-[10px] font-semibold text-primary-foreground" aria-label={`${resp.headers.length} headers`}>{resp.headers.length}</span>
				</TabsTrigger>
				<TabsTrigger value="cookies">
					Cookies
					{#if resp.cookies.length > 0}
						<span class="ml-1 rounded-full bg-primary px-1.5 text-[10px] font-semibold text-primary-foreground" aria-label={`${resp.cookies.length} cookies`}>{resp.cookies.length}</span>
					{/if}
				</TabsTrigger>
				<TabsTrigger value="timing">Timing</TabsTrigger>
				<TabsTrigger value="request">Request</TabsTrigger>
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

			<TabsContent value="body" class="mt-2 min-h-0 flex-1 flex-col data-[state=active]:flex">
				<ResponseBody {resp} />
			</TabsContent>

			<TabsContent value="headers" class="mt-2 min-h-0 flex-1 overflow-auto">
				<HeadersTable headers={resp.headers} />
			</TabsContent>

			<TabsContent value="cookies" class="mt-2 min-h-0 flex-1 overflow-auto">
				<CookiesPanel cookies={resp.cookies} />
			</TabsContent>

			<TabsContent value="timing" class="mt-2 min-h-0 flex-1 overflow-auto">
				<TimingPanel timing={resp.timing} redirected={resp.redirects.length > 0} />
			</TabsContent>

			<TabsContent value="request" class="mt-2 min-h-0 flex-1 overflow-auto">
				<RequestPanel {resp} />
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
