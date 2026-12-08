<script lang="ts">
	import { onMount } from 'svelte';
	import RequestEditor from '$lib/components/RequestEditor.svelte';
	import ResponseViewer from '$lib/components/ResponseViewer.svelte';
	import TopBar from '$lib/components/TopBar.svelte';
	import Sidebar from '$lib/components/Sidebar.svelte';
	import SaveDialog from '$lib/components/SaveDialog.svelte';
	import ShortcutsDialog from '$lib/components/ShortcutsDialog.svelte';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import { Toaster } from '$lib/components/ui/sonner';
	import EnvironmentDialog from '$lib/components/EnvironmentDialog.svelte';
	import { confirm } from '$lib/state/confirm.svelte';
	import { isTypingTarget, matchShortcut } from '$lib/shortcuts';
	import { debounce } from '$lib/debounce';
	import { loadWorkingDraft, saveWorkingDraft } from '$lib/working-draft';
	import { app } from '$lib/state/app.svelte';
	import { request } from '$lib/state/request.svelte';
	import { ui } from '$lib/state/ui.svelte';

	// Restore the previous session's working draft before the first render.
	const previous = loadWorkingDraft(localStorage);
	if (previous) request.restoreWorking(previous);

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

	onMount(() => {
		const stopTheme = ui.init();
		window.addEventListener('keydown', handleKeydown);
		window.addEventListener('pagehide', persistDraft.flush);
		void app.refreshCollections();
		void app.refreshEnvironments();
		return () => {
			stopTheme();
			window.removeEventListener('keydown', handleKeydown);
			window.removeEventListener('pagehide', persistDraft.flush);
			persistDraft.flush();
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
<ShortcutsDialog />
<EnvironmentDialog />
<ConfirmDialog />
<Toaster position="bottom-right" />
