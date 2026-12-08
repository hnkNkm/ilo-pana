<script lang="ts">
	import { Tabs, TabsContent, TabsList, TabsTrigger } from '$lib/components/ui/tabs';
	import { TAB_PANEL_FOCUS } from '$lib/tab-panel';
	import { Alert, AlertDescription } from '$lib/components/ui/alert';
	import { Button } from '$lib/components/ui/button';
	import Copy from '@lucide/svelte/icons/copy';
	import Download from '@lucide/svelte/icons/download';
	import CapturesPanel from '$lib/components/CapturesPanel.svelte';
	import CookiesPanel from '$lib/components/CookiesPanel.svelte';
	import HeadersTable from '$lib/components/HeadersTable.svelte';
	import RequestPanel from '$lib/components/RequestPanel.svelte';
	import ResponseBody from '$lib/components/ResponseBody.svelte';
	import TimingPanel from '$lib/components/TimingPanel.svelte';
	import { extractErrorMessage, formatBytes, getStatusColor } from '$lib/format';
	import { notify } from '$lib/notify';
	import { downloadInfo, type LastResult } from '$lib/response-state';
	import { activeResponseTab } from '$lib/response-tabs';
	import { isFindShortcut } from '$lib/shortcuts';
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
		const { extension } = downloadInfo(resp.contentType, resp.isBinary);
		const name = `response-${Date.now()}.${extension}`;
		void (resp.isBinary ? app.saveResponse(resp.bodyBase64, true, name) : app.saveResponse(resp.body, false, name));
	}

	const announcement = $derived(
		app.isLoading
			? 'Sending request'
			: result.kind === 'response'
				? `Response received: ${result.status || result.statusCode}, ${result.elapsedMs} milliseconds`
				: result.kind === 'cancelled'
					? 'Request cancelled'
					: ''
	);

	let selectedTab = $state('body');
	// The Captures trigger exists only for results with capture outcomes: resolve the selection against this result.
	const tab = $derived(activeResponseTab(selectedTab, resp?.captures.length ?? 0));
	let searchOpen = $state(false);
	let focusTick = $state(0);

	// Cmd/Ctrl+F searches the body while focus is anywhere in the response pane.
	function onPaneKeydown(e: KeyboardEvent) {
		if (!resp || !isFindShortcut(e)) return;
		e.preventDefault();
		selectedTab = 'body';
		searchOpen = true;
		focusTick++;
	}
</script>

<!-- The pane takes focus (tabindex -1) so Cmd/Ctrl+F works after clicking anywhere in it. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section class="flex h-full min-h-0 flex-col p-3 outline-none" aria-labelledby="response-heading" tabindex="-1" onkeydown={onPaneKeydown}>
	<h2 id="response-heading" class="sr-only">Response</h2>
	<!-- Announces progress and outcome to screen readers; the visible UI shows them on its own. -->
	<p class="sr-only" role="status" aria-live="polite">{announcement}</p>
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
			<div class="ml-auto flex items-center gap-1">
				{#if !resp.isBinary}
					<Button variant="ghost" size="icon" onclick={copyResponse} aria-label="Copy response body" title="Copy response body to clipboard">
						<Copy class="h-4 w-4" />
					</Button>
				{/if}
				<Button variant="ghost" size="icon" onclick={downloadResponse} aria-label="Save response body to a file" title="Save response body to a file">
					<Download class="h-4 w-4" />
				</Button>
			</div>
		</div>
		{#if resp.warning}
			<p class="mb-2 text-xs text-warning" role="status">{resp.warning}</p>
		{/if}

		<Tabs bind:value={() => tab, (v) => (selectedTab = v)} class="min-h-0 flex-1 gap-0">
			<TabsList class="grid w-full {resp.captures.length > 0 ? 'grid-cols-7' : 'grid-cols-6'}">
				<TabsTrigger value="body">Body</TabsTrigger>
				<TabsTrigger value="headers">
					Headers
					<span class="ml-1 rounded-full bg-primary px-1.5 text-[10px] font-semibold text-primary-foreground" aria-hidden="true">{resp.headers.length}</span>
					<span class="sr-only">, {resp.headers.length} headers</span>
				</TabsTrigger>
				<TabsTrigger value="cookies">
					Cookies
					{#if resp.cookies.length > 0}
						<span class="ml-1 rounded-full bg-primary px-1.5 text-[10px] font-semibold text-primary-foreground" aria-hidden="true">{resp.cookies.length}</span>
						<span class="sr-only">, {resp.cookies.length} cookies</span>
					{/if}
				</TabsTrigger>
				<TabsTrigger value="timing">Timing</TabsTrigger>
				<TabsTrigger value="request">Request</TabsTrigger>
				{#if resp.captures.length > 0}
					<TabsTrigger value="captures">
						Captures
						<span class="ml-1 rounded-full px-1.5 text-[10px] font-semibold {resp.captures.every((c: { ok: boolean }) => c.ok) ? 'bg-success text-success-foreground' : 'bg-destructive text-destructive-foreground'}" aria-hidden="true">{resp.captures.filter((c: { ok: boolean }) => c.ok).length}/{resp.captures.length}</span>
						<span class="sr-only">, {resp.captures.filter((c: { ok: boolean }) => c.ok).length} of {resp.captures.length} captured</span>
					</TabsTrigger>
				{/if}
				<TabsTrigger value="assertions">
					Assertions
					{#if assertionResults.length > 0}
						<span
							class="ml-1 rounded-full px-1.5 text-[10px] font-semibold {assertionPassedCount === assertionResults.length ? 'bg-success text-success-foreground' : 'bg-destructive text-destructive-foreground'}"
							aria-hidden="true"
						>{assertionPassedCount}/{assertionResults.length}</span>
						<span class="sr-only">, {assertionPassedCount} of {assertionResults.length} assertions passed</span>
					{/if}
				</TabsTrigger>
			</TabsList>

			<TabsContent value="body" class="{TAB_PANEL_FOCUS} mt-2 min-h-0 flex-1 flex-col data-[state=active]:flex">
				<ResponseBody {resp} bind:searchOpen {focusTick} onsave={downloadResponse} />
			</TabsContent>

			<TabsContent value="headers" class="{TAB_PANEL_FOCUS} mt-2 min-h-0 flex-1 overflow-auto">
				<HeadersTable headers={resp.headers} />
			</TabsContent>

			<TabsContent value="cookies" class="{TAB_PANEL_FOCUS} mt-2 min-h-0 flex-1 overflow-auto">
				<CookiesPanel cookies={resp.cookies} />
			</TabsContent>

			<TabsContent value="timing" class="{TAB_PANEL_FOCUS} mt-2 min-h-0 flex-1 overflow-auto">
				<TimingPanel timing={resp.timing} redirected={resp.redirects.length > 0} />
			</TabsContent>

			<TabsContent value="request" class="{TAB_PANEL_FOCUS} mt-2 min-h-0 flex-1 overflow-auto">
				<RequestPanel {resp} />
			</TabsContent>

			<TabsContent value="captures" class="{TAB_PANEL_FOCUS} mt-2 min-h-0 flex-1 overflow-auto">
				<CapturesPanel captures={resp.captures} capturedTo={resp.capturedTo} />
			</TabsContent>

			<TabsContent value="assertions" class="{TAB_PANEL_FOCUS} mt-2 min-h-0 flex-1 overflow-auto">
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
