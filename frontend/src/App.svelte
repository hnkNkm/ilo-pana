<script lang="ts">
	import { onMount } from 'svelte';
	import SplitView from '$lib/components/SplitView.svelte';
	import RequestEditor from '$lib/components/RequestEditor.svelte';
	import ResponseViewer from '$lib/components/ResponseViewer.svelte';
	import TopBar from '$lib/components/TopBar.svelte';
	import Sidebar from '$lib/components/Sidebar.svelte';
	import SaveDialog from '$lib/components/SaveDialog.svelte';
	import DropOverlay from '$lib/components/DropOverlay.svelte';
	import ShortcutsDialog from '$lib/components/ShortcutsDialog.svelte';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import { Toaster } from '$lib/components/ui/sonner';
	import EnvironmentDialog from '$lib/components/EnvironmentDialog.svelte';
	import { confirm } from '$lib/state/confirm.svelte';
	import { isTypingTarget, matchShortcut } from '$lib/shortcuts';
	import { dragHasFiles } from '$lib/import-detect';
	import { debounce } from '$lib/debounce';
	import { loadWorkingDraft, saveWorkingDraft } from '$lib/working-draft';
	import { app } from '$lib/state/app.svelte';
	import { request } from '$lib/state/request.svelte';
	import { ui } from '$lib/state/ui.svelte';

	// Restore the previous session's working draft before the first render.
	const previous = loadWorkingDraft(localStorage);
	if (previous) request.restoreWorking(previous);

	// Keep the selected environment's variables at hand for previews and completion.
	$effect(() => {
		request.environment;
		void app.syncEnvironmentVariables();
	});

	// Persist the working draft (debounced) so unsent edits survive a restart.
	const persistDraft = debounce(() => saveWorkingDraft(localStorage, request.snapshot(), request.isDirty), 500);
	$effect(() => {
		request.snapshot();
		request.isDirty;
		persistDraft();
	});

	function handleKeydown(e: KeyboardEvent) {
		const shortcut = matchShortcut({
			key: e.key,
			metaKey: e.metaKey,
			ctrlKey: e.ctrlKey,
			altKey: e.altKey,
			shiftKey: e.shiftKey,
			isComposing: e.isComposing,
			typing: isTypingTarget(e.target as HTMLElement | null),
		});
		if (!shortcut) return;
		// While a dialog is open, shortcuts must not act on the editor behind it.
		const modalOpen = ui.saveDialogOpen || ui.environmentDialogOpen || ui.shortcutsOpen || confirm.pending !== null;
		if (modalOpen) return;
		if (shortcut === 'cancel') {
			// Esc only belongs to the app while a request is running.
			if (!app.isLoading) return;
			e.preventDefault();
			app.cancel();
			return;
		}
		e.preventDefault();
		switch (shortcut) {
			case 'send':
				void app.send();
				break;
			case 'save':
				ui.saveDialogOpen = true;
				break;
			case 'focusUrl': {
				const url = document.getElementById('request-url') as HTMLInputElement | null;
				url?.focus();
				url?.select();
				break;
			}
			case 'help':
				ui.shortcutsOpen = true;
				break;
		}
	}

	// Dropped files are read by the page (File API); no file path is involved.
	// Handling every file drop also keeps the webview from navigating to the file.
	let dragDepth = 0;
	function handleDragEnter(e: DragEvent) {
		if (!dragHasFiles(e.dataTransfer?.types)) return;
		e.preventDefault();
		dragDepth++;
		ui.dragging = true;
	}
	function handleDragOver(e: DragEvent) {
		if (!dragHasFiles(e.dataTransfer?.types)) return;
		e.preventDefault();
		if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy';
	}
	function handleDragLeave(e: DragEvent) {
		if (!dragHasFiles(e.dataTransfer?.types)) return;
		dragDepth = Math.max(0, dragDepth - 1);
		if (dragDepth === 0) ui.dragging = false;
	}
	function handleDrop(e: DragEvent) {
		if (!dragHasFiles(e.dataTransfer?.types)) return;
		e.preventDefault();
		dragDepth = 0;
		ui.dragging = false;
		const file = e.dataTransfer?.files[0];
		if (file) void app.importDroppedFile(file);
	}

	onMount(() => {
		const stopTheme = ui.init();
		window.addEventListener('dragenter', handleDragEnter, true);
		window.addEventListener('dragover', handleDragOver, true);
		window.addEventListener('dragleave', handleDragLeave, true);
		window.addEventListener('drop', handleDrop, true);
		window.addEventListener('keydown', handleKeydown);
		window.addEventListener('pagehide', persistDraft.flush);
		void app.refreshCollections();
		void app.refreshEnvironments();
		void app.refreshAssertionKinds();
		void app.refreshCaptureSources();
		void app.refreshSensitiveHeaders();
		return () => {
			stopTheme();
			window.removeEventListener('dragenter', handleDragEnter, true);
			window.removeEventListener('dragover', handleDragOver, true);
			window.removeEventListener('dragleave', handleDragLeave, true);
			window.removeEventListener('drop', handleDrop, true);
			window.removeEventListener('keydown', handleKeydown);
			window.removeEventListener('pagehide', persistDraft.flush);
			persistDraft.flush();
		};
	});
</script>

<a
	href="#request-url"
	class="sr-only z-50 rounded-md bg-primary px-3 py-2 text-sm text-primary-foreground focus:not-sr-only focus:fixed focus:left-3 focus:top-3"
	onclick={(e) => {
		e.preventDefault();
		document.getElementById('request-url')?.focus();
	}}>Skip to the request</a>
<div class="flex h-dvh flex-col bg-background text-foreground">
	<TopBar />
	<div class="flex min-h-0 flex-1">
		{#if ui.sidebarOpen}
			<Sidebar />
		{/if}
		<main class="flex min-h-0 min-w-0 flex-1 flex-col">
			<SplitView ratio={ui.splitRatio} oncommit={(r) => ui.setSplitRatio(r)} label="Resize the request and response panes">
				{#snippet top()}
					<!-- the request pane scrolls on its own; the URL bar stays pinned inside it -->
					<div class="h-full overflow-y-auto" data-testid="request-pane">
						<RequestEditor />
					</div>
				{/snippet}
				{#snippet bottom()}
					<ResponseViewer result={app.lastResult} />
				{/snippet}
			</SplitView>
		</main>
	</div>
</div>

<DropOverlay />
<SaveDialog />
<ShortcutsDialog />
<EnvironmentDialog />
<ConfirmDialog />
<Toaster position="bottom-right" />
