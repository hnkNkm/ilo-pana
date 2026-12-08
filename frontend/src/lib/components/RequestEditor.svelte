<script lang="ts">
	import { Tabs, TabsContent, TabsList, TabsTrigger } from '$lib/components/ui/tabs';
	import { TAB_PANEL_FOCUS } from '$lib/tab-panel';
	import UrlBar from '$lib/components/UrlBar.svelte';
	import ResolvedUrl from '$lib/components/ResolvedUrl.svelte';
	import OptionsBar from '$lib/components/OptionsBar.svelte';
	import KeyValueTable from '$lib/components/KeyValueTable.svelte';
	import AuthTab from '$lib/components/AuthTab.svelte';
	import AssertionsTab from '$lib/components/AssertionsTab.svelte';
	import CapturesTab from '$lib/components/CapturesTab.svelte';
	import BodyTab from '$lib/components/BodyTab.svelte';
	import { request } from '$lib/state/request.svelte';
	import { ui } from '$lib/state/ui.svelte';

	// The Body tab is unavailable for HEAD; fall back so a disabled tab cannot stay open.
	const shownTab = $derived(ui.requestTab === 'body' && request.method === 'HEAD' ? 'params' : ui.requestTab);
</script>

{#snippet count(n: number)}
	{#if n > 0}
		<span class="ml-1 rounded-full bg-primary px-1.5 text-[10px] font-semibold text-primary-foreground" aria-hidden="true">{n}</span>
		<span class="sr-only">, {n} active</span>
	{/if}
{/snippet}

<section class="space-y-3 px-3 pb-3" aria-labelledby="request-heading">
	<h2 id="request-heading" class="sr-only">Request</h2>
	<!-- Pinned to the top of the scrolling request pane, so the URL and Send stay in reach with a tall body. -->
	<div class="sticky top-0 z-20 -mx-3 border-b bg-background px-3 pb-2 pt-3">
		<UrlBar />
	</div>
	<ResolvedUrl />

	{#if request.blockedReason}
		<p class="text-xs text-warning" role="status">{request.blockedReason}</p>
	{/if}
	{#if request.bodyWarn && request.method === 'HEAD'}
		<p class="text-xs text-warning" role="status">{request.bodyWarn}</p>
	{/if}

	<OptionsBar />

	<Tabs bind:value={() => shownTab, (v) => (ui.requestTab = v)} class="w-full">
		<TabsList class="grid w-full grid-cols-7">
			<TabsTrigger value="params">Params{@render count(request.paramCount)}</TabsTrigger>
			<TabsTrigger value="headers">Headers{@render count(request.headerCount)}</TabsTrigger>
			<TabsTrigger value="auth">
				Auth
				{#if request.authNeedsReentry}
					<span class="ml-1 text-warning" title="Re-enter the secret" aria-hidden="true">●</span>
					<span class="sr-only">, secret must be re-entered</span>
				{/if}
			</TabsTrigger>
			<TabsTrigger value="variables">Variables{@render count(request.variableCount)}</TabsTrigger>
			<TabsTrigger value="assertions">Assertions{@render count(request.assertionCount)}</TabsTrigger>
			<TabsTrigger value="captures">Captures{@render count(request.captureCount)}</TabsTrigger>
			<TabsTrigger value="body" disabled={request.method === 'HEAD'}>Body</TabsTrigger>
		</TabsList>

		<TabsContent value="params" class="{TAB_PANEL_FOCUS} space-y-2">
			<p class="text-xs text-muted-foreground">Query parameters are merged into the URL automatically.</p>
			<KeyValueTable
				bind:rows={request.queryParams}
				showEnabled
				keyPlaceholder="Parameter name"
				valuePlaceholder="Parameter value"
				addLabel="Add Parameter"
				rowLabel="parameter"
				onchange={() => request.rebuildUrlFromParams()}
			/>
		</TabsContent>

		<TabsContent value="headers" class="{TAB_PANEL_FOCUS} space-y-2">
			<KeyValueTable
				bind:rows={request.headers}
				showEnabled
				warnDuplicates
				variableValues
				keyPlaceholder="Header name"
				valuePlaceholder="Header value"
				addLabel="Add Header"
				rowLabel="header"
			/>
		</TabsContent>

		<TabsContent value="auth" class="{TAB_PANEL_FOCUS} space-y-3">
			<AuthTab />
		</TabsContent>

		<TabsContent value="variables" class="{TAB_PANEL_FOCUS} space-y-2">
			<p class="text-xs text-muted-foreground">
				{'Variables are referenced with {{NAME}} syntax in the URL, headers, and body.'}
			</p>
			<KeyValueTable
				bind:rows={request.variables}
				showEnabled
				keyPlaceholder="Variable name"
				valuePlaceholder="Variable value"
				addLabel="Add Variable"
				rowLabel="variable"
			/>
		</TabsContent>

		<TabsContent value="assertions" class="{TAB_PANEL_FOCUS} space-y-2">
			<AssertionsTab />
		</TabsContent>

		<TabsContent value="captures" class="{TAB_PANEL_FOCUS} space-y-2">
			<CapturesTab />
		</TabsContent>

		<TabsContent value="body" class={TAB_PANEL_FOCUS}>
			<BodyTab />
		</TabsContent>
	</Tabs>
</section>
