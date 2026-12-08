<script lang="ts">
	import { onMount } from 'svelte';
	import RequestEditor from '$lib/components/RequestEditor.svelte';
	import ResponseViewer from '$lib/components/ResponseViewer.svelte';
	import TopBar from '$lib/components/TopBar.svelte';
	import Sidebar from '$lib/components/Sidebar.svelte';
	import SaveDialog from '$lib/components/SaveDialog.svelte';
	import EnvironmentDialog from '$lib/components/EnvironmentDialog.svelte';
	import { app } from '$lib/state/app.svelte';
	import { ui } from '$lib/state/ui.svelte';

	function handleKeydown(e: KeyboardEvent) {
		if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
			e.preventDefault();
			void app.send();
		}
	}

	onMount(() => {
		const stopTheme = ui.init();
		window.addEventListener('keydown', handleKeydown);
		void app.refreshCollections();
		void app.refreshEnvironments();
		return () => {
			stopTheme();
			window.removeEventListener('keydown', handleKeydown);
		};
	});
</script>

<div class="flex h-dvh flex-col bg-background text-foreground">
	<TopBar />
	<div class="flex min-h-0 flex-1">
		{#if ui.sidebarOpen}
			<Sidebar />
		{/if}
		<main class="flex min-w-0 flex-1 flex-col">
			<div class="max-h-[55%] shrink-0 overflow-y-auto border-b">
				<RequestEditor />
			</div>
			<div class="min-h-0 flex-1">
				<ResponseViewer result={app.lastResult} />
			</div>
		</main>
	</div>
</div>

<SaveDialog />
<EnvironmentDialog />
