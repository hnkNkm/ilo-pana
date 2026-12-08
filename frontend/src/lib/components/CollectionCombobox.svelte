<script lang="ts">
	import { Input } from '$lib/components/ui/input';
	import { collectionOptions } from '$lib/collection-rules';
	import { app } from '$lib/state/app.svelte';

	let { value = $bindable(''), id } = $props<{ value?: string; id: string }>();

	const uid = $props.id();
	const listId = `${uid}-list`;

	let open = $state(false);
	let highlighted = $state(0);

	const options = $derived(collectionOptions(app.collections, value));
	const showList = $derived(open && options.length > 0);
	const active = $derived(Math.min(highlighted, Math.max(0, options.length - 1)));

	function choose(name: string) {
		value = name;
		open = false;
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			if (!showList) {
				open = true;
				return;
			}
			highlighted = (active + (e.key === 'ArrowDown' ? 1 : -1) + options.length) % options.length;
		} else if (e.key === 'Enter' && showList) {
			// takes the highlighted choice instead of submitting the form
			e.preventDefault();
			choose(options[active].name);
		} else if (e.key === 'Escape' && showList) {
			// closes the list first; the dialog stays
			e.preventDefault();
			e.stopPropagation();
			open = false;
		}
	}
</script>

<div class="relative">
	<Input
		{id}
		type="text"
		placeholder="Choose a collection or type a new name"
		autocomplete="off"
		bind:value
		role="combobox"
		aria-expanded={showList}
		aria-controls={listId}
		aria-autocomplete="list"
		aria-activedescendant={showList ? `${listId}-${active}` : undefined}
		class="font-mono"
		oninput={() => {
			open = true;
			highlighted = 0;
		}}
		onfocus={() => (open = true)}
		onblur={() => (open = false)}
		{onkeydown}
	/>
	{#if showList}
		<ul
			id={listId}
			role="listbox"
			aria-label="Collections"
			class="absolute inset-x-0 top-full z-50 mt-1 max-h-48 overflow-auto rounded-md border bg-popover py-1 text-popover-foreground shadow-md"
		>
			{#each options as option, i (`${option.kind}:${option.name}`)}
				<!-- mousedown keeps focus in the field so blur does not close the list first -->
				<li
					id={`${listId}-${i}`}
					role="option"
					aria-selected={i === active}
					class="flex cursor-pointer items-center justify-between gap-2 px-3 py-1.5 text-sm {i === active ? 'bg-accent text-accent-foreground' : ''}"
					onmousedown={(e) => {
						e.preventDefault();
						choose(option.name);
					}}
				>
					{#if option.kind === 'new'}
						<span>New collection <span class="font-mono font-semibold">"{option.name}"</span></span>
					{:else}
						<span class="font-mono">{option.name}</span>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</div>
