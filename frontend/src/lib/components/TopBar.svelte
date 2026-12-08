<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import PanelLeft from '@lucide/svelte/icons/panel-left';
	import Keyboard from '@lucide/svelte/icons/keyboard';
	import EnvironmentSelect from '$lib/components/EnvironmentSelect.svelte';
	import ThemeToggle from '$lib/components/ThemeToggle.svelte';
	import { ui } from '$lib/state/ui.svelte';
</script>

<header class="flex h-12 shrink-0 items-center gap-2 border-b bg-card px-3">
	<Button
		variant="ghost"
		size="icon"
		onclick={() => ui.toggleSidebar()}
		aria-label={ui.sidebarOpen ? 'Hide sidebar' : 'Show sidebar'}
		aria-pressed={ui.sidebarOpen}
	>
		<PanelLeft class="h-4 w-4" />
	</Button>
	<h1 class="text-base font-semibold tracking-tight">ilo-pana</h1>
	<div class="ml-auto flex items-center gap-2">
		<EnvironmentSelect />
		<Button variant="ghost" size="icon" onclick={() => (ui.shortcutsOpen = true)} aria-label="Keyboard shortcuts" title="Keyboard shortcuts">
			<Keyboard class="h-4 w-4" />
		</Button>
		<ThemeToggle />
	</div>
</header>
