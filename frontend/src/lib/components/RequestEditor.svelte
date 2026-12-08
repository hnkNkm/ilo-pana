<script lang="ts">
	import { Card, CardContent, CardHeader, CardTitle } from '$lib/components/ui/card';
	import { Tabs, TabsContent, TabsList, TabsTrigger } from '$lib/components/ui/tabs';
	import UrlBar from '$lib/components/UrlBar.svelte';
	import OptionsBar from '$lib/components/OptionsBar.svelte';
	import CollectionSaveBar from '$lib/components/CollectionSaveBar.svelte';
	import KeyValueTable from '$lib/components/KeyValueTable.svelte';
	import AuthTab from '$lib/components/AuthTab.svelte';
	import AssertionsTab from '$lib/components/AssertionsTab.svelte';
	import BodyTab from '$lib/components/BodyTab.svelte';
	import { request } from '$lib/state/request.svelte';

	// The Body tab is unavailable for HEAD; fall back so a disabled tab cannot stay open.
	let activeTab = $state('params');
	const shownTab = $derived(activeTab === 'body' && request.method === 'HEAD' ? 'params' : activeTab);
</script>

<Card class="shadow-lg border-slate-200 dark:border-slate-800">
	<CardHeader class="bg-gradient-to-r from-slate-50 to-slate-100 dark:from-slate-900 dark:to-slate-800">
		<CardTitle class="flex items-center gap-2">
			<svg class="h-5 w-5 text-blue-600" fill="none" stroke="currentColor" viewBox="0 0 24 24">
				<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13 10V3L4 14h7v7l9-11h-7z" />
			</svg>
			Request Configuration
		</CardTitle>
	</CardHeader>
	<CardContent class="space-y-4 pt-6">
		<UrlBar />

		{#if request.blockedReason}
			<p class="text-xs text-amber-600 dark:text-amber-400">{request.blockedReason}</p>
		{/if}
		{#if request.bodyWarn && request.method === 'HEAD'}
			<p class="text-xs text-amber-600 dark:text-amber-400">{request.bodyWarn}</p>
		{/if}

		<OptionsBar />

		<CollectionSaveBar />

		<Tabs bind:value={() => shownTab, (v) => (activeTab = v)} class="w-full">
			<TabsList class="grid w-full grid-cols-6">
				<TabsTrigger value="params">Params</TabsTrigger>
				<TabsTrigger value="headers">Headers</TabsTrigger>
				<TabsTrigger value="auth">
					Auth
					{#if request.authNeedsReentry}
						<span class="ml-1 text-amber-500" title="Re-enter the secret" aria-label="Secret must be re-entered">●</span>
					{/if}
				</TabsTrigger>
				<TabsTrigger value="variables">Variables</TabsTrigger>
				<TabsTrigger value="assertions">Assertions</TabsTrigger>
				<TabsTrigger value="body" disabled={request.method === 'HEAD'}>Body</TabsTrigger>
			</TabsList>

			<TabsContent value="params" class="space-y-2">
				<p class="text-xs text-slate-500 dark:text-slate-400">
					Query parameters are merged into the URL automatically.
				</p>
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

			<TabsContent value="headers" class="space-y-2">
				<KeyValueTable
					bind:rows={request.headers}
					keyPlaceholder="Header name"
					valuePlaceholder="Header value"
					addLabel="Add Header"
					rowLabel="header"
				/>
			</TabsContent>

			<TabsContent value="auth" class="space-y-3">
				<AuthTab />
			</TabsContent>

			<TabsContent value="variables" class="space-y-2">
				<p class="text-xs text-slate-500 dark:text-slate-400">
					{'Variables are referenced with {{NAME}} syntax in the URL, headers, and body.'}
				</p>
				<KeyValueTable
					bind:rows={request.variables}
					keyPlaceholder="Variable name"
					valuePlaceholder="Variable value"
					addLabel="Add Variable"
					rowLabel="variable"
				/>
			</TabsContent>

			<TabsContent value="assertions" class="space-y-2">
				<AssertionsTab />
			</TabsContent>

			<TabsContent value="body">
				<BodyTab />
			</TabsContent>
		</Tabs>
	</CardContent>
</Card>
