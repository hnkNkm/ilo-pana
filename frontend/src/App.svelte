<script lang="ts">
	import { onMount, tick } from 'svelte';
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
	import TabStrip from '$lib/components/TabStrip.svelte';
	import { isTypingTarget, matchShortcut, matchTabShortcut, type KeyInfo } from '$lib/shortcuts';
	import { dragHasFiles } from '$lib/import-detect';
	import { onMenuAction } from '$lib/app-client';
	import { debounce } from '$lib/debounce';
	import { loadTabs, saveTabs } from '$lib/tabs-persistence';
	import { app } from '$lib/state/app.svelte';
	import { request } from '$lib/state/request.svelte';
	import { ui } from '$lib/state/ui.svelte';

	// Restore the previous session's tabs (or its single working draft) before the first render.
	const previous = loadTabs(localStorage);
	if (previous) app.tabs.restore(previous);

	// Keep the selected environment's variables at hand for previews and completion.
	$effect(() => {
		request.environment;
		void app.syncEnvironmentVariables();
	});

	// Persist the open tabs (debounced) so unsent edits survive a restart.
	const persistDraft = debounce(() => saveTabs(localStorage, app.tabs.snapshot(), app.tabs.activeIndex), 500);
	$effect(() => {
		app.tabs.snapshot();
		app.tabs.activeIndex;
		persistDraft();
	});

	async function focusUrlSoon() {
		await tick();
		document.getElementById('request-url')?.focus();
	}

	function handleKeydown(e: KeyboardEvent) {
		const info: KeyInfo = {
			key: e.key,
			metaKey: e.metaKey,
			ctrlKey: e.ctrlKey,
			altKey: e.altKey,
			shiftKey: e.shiftKey,
			isComposing: e.isComposing,
			typing: isTypingTarget(e.target as HTMLElement | null),
		};
		// While a dialog is open, shortcuts must not act on the editor behind it.
		const modalOpen = ui.saveDialogOpen || ui.environmentDialogOpen || ui.shortcutsOpen || confirm.pending !== null;
		const tabShortcut = matchTabShortcut(info);
		if (tabShortcut) {
			if (modalOpen) return;
			e.preventDefault();
			switch (tabShortcut.kind) {
				case 'new':
					app.newTab();
					void focusUrlSoon();
					break;
				case 'close':
					void app.closeActiveTab();
					break;
				case 'next':
					app.tabs.cycle(1);
					break;
				case 'prev':
					app.tabs.cycle(-1);
					break;
				case 'number':
					app.tabs.activateNumber(tabShortcut.n);
					break;
			}
			return;
		}
		const shortcut = matchShortcut(info);
		if (!shortcut) return;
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
		const stopMenu = onMenuAction((action) => {
			if (ui.saveDialogOpen || ui.environmentDialogOpen || ui.shortcutsOpen || confirm.pending !== null) return;
			if (action === 'new-tab') {
				app.newTab();
				void focusUrlSoon();
			} else if (action === 'close-tab') void app.closeActiveTab();
			else if (action === 'save-request') ui.saveDialogOpen = true;
			else ui.shortcutsOpen = true;
		});
		void app.refreshCollections();
		void app.refreshEnvironments();
		void app.refreshAssertionKinds();
		void app.refreshCaptureSources();
		void app.refreshSensitiveHeaders();
		return () => {
			stopTheme();
			stopMenu();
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
			<TabStrip />
			<div id="request-tabpanel" role="tabpanel" aria-labelledby={`request-tab-${app.tabs.active.id}`} class="flex min-h-0 flex-1 flex-col">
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
			</div>
		</main>
	</div>
</div>

<DropOverlay />
<SaveDialog />
<ShortcutsDialog />
<EnvironmentDialog />
<ConfirmDialog />
<Toaster position="bottom-right" />
