<script lang="ts">
	import './app.css';
	import { onMount } from 'svelte';
	import { Card, CardDescription, CardHeader, CardTitle } from '$lib/components/ui/card';
	import RequestEditor from '$lib/components/RequestEditor.svelte';
	import HistoryPanel from '$lib/components/HistoryPanel.svelte';
	import CollectionsPanel from '$lib/components/CollectionsPanel.svelte';
	import EnvironmentPanel from '$lib/components/EnvironmentPanel.svelte';
	import ResponseViewer from '$lib/components/ResponseViewer.svelte';
	import { app } from '$lib/state/app.svelte';

	function handleKeydown(e: KeyboardEvent) {
		if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
			e.preventDefault();
			void app.send();
		}
	}

	onMount(() => {
		window.addEventListener('keydown', handleKeydown);
		void app.refreshCollections();
		void app.refreshEnvironments();
		return () => window.removeEventListener('keydown', handleKeydown);
	});
</script>

<main class="min-h-screen bg-gradient-to-br from-slate-50 to-slate-100 dark:from-slate-950 dark:to-slate-900 p-4">
	<div class="space-y-4">
		<!-- Header -->
		<Card class="border-0 bg-gradient-to-r from-blue-600 to-purple-600 text-white shadow-xl">
			<CardHeader class="pb-3">
				<div class="flex items-center gap-3">
					<div class="rounded-lg bg-white/20 p-2 backdrop-blur">
						<svg class="h-8 w-8" fill="none" stroke="currentColor" viewBox="0 0 24 24">
							<path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M8 12h.01M12 12h.01M16 12h.01M21 12c0 4.418-4.03 8-9 8a9.863 9.863 0 01-4.255-.949L3 20l1.395-3.72C3.512 15.042 3 13.574 3 12c0-4.418 4.03-8 9-8s9 3.582 9 8z" />
						</svg>
					</div>
					<div>
						<CardTitle class="text-3xl font-bold text-white">API Tester</CardTitle>
						<CardDescription class="text-blue-50">Test HTTP APIs with a modern, easy-to-use interface</CardDescription>
					</div>
				</div>
			</CardHeader>
		</Card>

		<RequestEditor />

		{#if app.history.length > 0}
			<HistoryPanel />
		{/if}

		{#if app.collections.length > 0}
			<CollectionsPanel />
		{/if}

		<EnvironmentPanel />

		<!-- Response Section -->
		<ResponseViewer result={app.lastResult} />
	</div>
</main>

<style>
	:global(body) {
		margin: 0;
		padding: 0;
	}
</style>
