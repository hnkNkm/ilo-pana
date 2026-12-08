<script lang="ts">
	import { Toaster as Sonner, type ToasterProps } from "svelte-sonner";
	import { ui } from "$lib/state/ui.svelte";

	let { ...restProps }: ToasterProps = $props();
</script>

<Sonner
	theme={ui.resolvedTheme}
	class="toaster group"
	style="--normal-bg: var(--popover); --normal-text: var(--popover-foreground); --normal-border: var(--border);"
	{...restProps}
/>
