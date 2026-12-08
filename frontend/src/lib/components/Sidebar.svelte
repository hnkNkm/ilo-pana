<script lang="ts">
	import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from '$lib/components/ui/accordion';
	import Folder from '@lucide/svelte/icons/folder';
	import History from '@lucide/svelte/icons/history';
	import Globe from '@lucide/svelte/icons/globe';
	import CollectionsPanel from '$lib/components/CollectionsPanel.svelte';
	import HistoryPanel from '$lib/components/HistoryPanel.svelte';
	import EnvironmentPanel from '$lib/components/EnvironmentPanel.svelte';
	import { app } from '$lib/state/app.svelte';

	let open = $state(['collections', 'history', 'environments']);
</script>

<aside class="flex w-[260px] shrink-0 flex-col overflow-y-auto border-r bg-sidebar text-sidebar-foreground" aria-label="Collections, history and environments">
	<h2 class="sr-only">Collections, history and environments</h2>
	<Accordion type="multiple" bind:value={open} class="px-3">
		<AccordionItem value="collections">
			<AccordionTrigger class="py-2.5 items-center">
				<span class="flex items-center gap-2"><Folder class="h-4 w-4" /> Collections <span class="text-xs font-normal text-muted-foreground">{app.collections.length}</span></span>
			</AccordionTrigger>
			<AccordionContent><CollectionsPanel /></AccordionContent>
		</AccordionItem>
		<AccordionItem value="history">
			<AccordionTrigger class="py-2.5 items-center">
				<span class="flex items-center gap-2"><History class="h-4 w-4" /> History <span class="text-xs font-normal text-muted-foreground">{app.history.length}</span></span>
			</AccordionTrigger>
			<AccordionContent><HistoryPanel /></AccordionContent>
		</AccordionItem>
		<AccordionItem value="environments" class="border-b-0">
			<AccordionTrigger class="py-2.5 items-center">
				<span class="flex items-center gap-2"><Globe class="h-4 w-4" /> Environments <span class="text-xs font-normal text-muted-foreground">{app.environments.length}</span></span>
			</AccordionTrigger>
			<AccordionContent><EnvironmentPanel /></AccordionContent>
		</AccordionItem>
	</Accordion>
</aside>
