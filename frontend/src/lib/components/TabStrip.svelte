<script lang="ts">
	import { tick } from 'svelte';
	import { Button } from '$lib/components/ui/button';
	import LoaderCircle from '@lucide/svelte/icons/loader-circle';
	import Plus from '@lucide/svelte/icons/plus';
	import X from '@lucide/svelte/icons/x';
	import { methodColorClass } from '$lib/format';
	import { shortcutLabel } from '$lib/shortcuts';
	import { cycleIndex } from '$lib/tab-model';
	import { app } from '$lib/state/app.svelte';
	import { ui } from '$lib/state/ui.svelte';

	const tabs = $derived(app.tabs.all);
	const activeId = $derived(app.tabs.active.id);

	function tabId(id: string) {
		return `request-tab-${id}`;
	}

	// The shown tab stays visible when the strip scrolls.
	$effect(() => {
		document.getElementById(tabId(activeId))?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
	});

	async function focusUrl() {
		await tick();
		document.getElementById('request-url')?.focus();
	}

	function openTab() {
		app.newTab();
		void focusUrl();
	}

	/** Arrow keys move between tabs (the one moved to is shown), Home/End jump, Delete closes. */
	async function onKeydown(e: KeyboardEvent, index: number) {
		if (e.altKey || e.ctrlKey || e.metaKey) return;
		let to = -1;
		if (e.key === 'ArrowRight') to = cycleIndex(index, 1, tabs.length);
		else if (e.key === 'ArrowLeft') to = cycleIndex(index, -1, tabs.length);
		else if (e.key === 'Home') to = 0;
		else if (e.key === 'End') to = tabs.length - 1;
		else if (e.key === 'Delete') {
			e.preventDefault();
			await app.closeTab(tabs[index].id);
			return;
		} else return;
		e.preventDefault();
		app.tabs.activate(tabs[to].id);
		await tick();
		document.getElementById(tabId(tabs[to].id))?.focus();
	}

	function onAuxClick(e: MouseEvent, id: string) {
		// middle click closes
		if (e.button !== 1) return;
		e.preventDefault();
		void app.closeTab(id);
	}
</script>

<div class="flex shrink-0 items-stretch border-b bg-muted/30">
	<div role="tablist" aria-label="Request tabs" class="flex min-w-0 flex-1 overflow-x-auto">
		{#each tabs as tab, i (tab.id)}
			{@const active = tab.id === activeId}
			<div
				class="group relative flex shrink-0 items-center border-r {active ? 'bg-background shadow-[inset_0_2px_0_var(--primary)]' : 'text-muted-foreground hover:bg-accent hover:text-foreground'}"
			>
				<button
					role="tab"
					id={tabId(tab.id)}
					aria-selected={active}
					aria-controls="request-tabpanel"
					tabindex={active ? 0 : -1}
					title={`${tab.req.method} ${tab.req.url || '(no URL yet)'}`}
					class="flex max-w-52 items-center gap-1.5 py-2 pl-3 pr-1 text-xs outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
					onclick={() => app.tabs.activate(tab.id)}
					onmousedown={(e) => e.button === 1 && e.preventDefault()}
					onauxclick={(e) => onAuxClick(e, tab.id)}
					onkeydown={(e) => onKeydown(e, i)}
				>
					<span class="truncate {active ? 'text-foreground' : ''}">
						{#if tab.savedAs === null && tab.req.url.trim() !== ''}
							<span class="font-semibold {methodColorClass(tab.req.method)}">{tab.req.method}</span>{tab.title.slice(tab.req.method.length)}
						{:else}
							{tab.title}
						{/if}
					</span>
					{#if tab.isLoading}
						<LoaderCircle class="h-3 w-3 shrink-0 animate-spin motion-reduce:animate-none" aria-hidden="true" />
						<span class="sr-only">, sending</span>
					{/if}
					{#if tab.isDirty && !tab.isLoading}
						<span class="h-1.5 w-1.5 shrink-0 rounded-full bg-warning" aria-hidden="true"></span>
						<span class="sr-only">, unsaved changes</span>
					{/if}
				</button>
				<button
					tabindex="-1"
					class="mr-1 rounded p-0.5 text-muted-foreground outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring {active ? '' : 'opacity-0 group-focus-within:opacity-100 group-hover:opacity-100'}"
					aria-label={`Close tab ${tab.title}`}
					title="Close tab (middle-click)"
					onclick={() => app.closeTab(tab.id)}
				>
					<X class="h-3.5 w-3.5" />
				</button>
			</div>
		{/each}
	</div>
	<Button
		variant="ghost"
		size="icon"
		class="h-auto w-9 shrink-0 rounded-none"
		onclick={openTab}
		disabled={!app.tabs.canOpen}
		aria-label="New tab"
		title={`New tab (${shortcutLabel('newTab', ui.isMac)})`}
	>
		<Plus class="h-4 w-4" />
	</Button>
</div>
