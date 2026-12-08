<script lang="ts">
	import {
		DropdownMenu,
		DropdownMenuContent,
		DropdownMenuRadioGroup,
		DropdownMenuRadioItem,
		DropdownMenuTrigger,
	} from '$lib/components/ui/dropdown-menu';
	import { buttonVariants } from '$lib/components/ui/button';
	import Sun from '@lucide/svelte/icons/sun';
	import Moon from '@lucide/svelte/icons/moon';
	import Monitor from '@lucide/svelte/icons/monitor';
	import { parseThemePreference } from '$lib/theme';
	import { ui } from '$lib/state/ui.svelte';
</script>

<DropdownMenu>
	<DropdownMenuTrigger class={buttonVariants({ variant: 'ghost', size: 'icon' })} aria-label="Theme">
		{#if ui.resolvedTheme === 'dark'}
			<Moon class="h-4 w-4" />
		{:else}
			<Sun class="h-4 w-4" />
		{/if}
	</DropdownMenuTrigger>
	<DropdownMenuContent align="end">
		<DropdownMenuRadioGroup value={ui.theme} onValueChange={(v) => ui.setTheme(parseThemePreference(v))}>
			<DropdownMenuRadioItem value="light"><Sun /> Light</DropdownMenuRadioItem>
			<DropdownMenuRadioItem value="dark"><Moon /> Dark</DropdownMenuRadioItem>
			<DropdownMenuRadioItem value="system"><Monitor /> System</DropdownMenuRadioItem>
		</DropdownMenuRadioGroup>
	</DropdownMenuContent>
</DropdownMenu>
