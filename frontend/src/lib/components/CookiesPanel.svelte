<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import Copy from '@lucide/svelte/icons/copy';
	import Eye from '@lucide/svelte/icons/eye';
	import EyeOff from '@lucide/svelte/icons/eye-off';
	import { writeClipboard } from '$lib/app-client';
	import { extractErrorMessage } from '$lib/format';
	import { notify } from '$lib/notify';
	import { cookieFlags, cookieLifetime } from '$lib/response-details';
	import type { CookieInfo } from '$lib/response-state';
	import { MASKED_VALUE } from '$lib/sensitive-headers';

	let { cookies } = $props<{ cookies: CookieInfo[] }>();

	// Cookie values are credentials as much as the Set-Cookie header is: hidden until revealed.
	let revealed = $state<Set<number>>(new Set());

	function toggle(index: number) {
		const next = new Set(revealed);
		if (next.has(index)) next.delete(index);
		else next.add(index);
		revealed = next;
	}

	async function copy(cookie: CookieInfo) {
		try {
			await writeClipboard(cookie.value);
			notify.success(`Copied cookie ${cookie.name}`);
		} catch (e) {
			notify.error(extractErrorMessage(e));
		}
	}
</script>

{#if cookies.length === 0}
	<p class="text-sm text-muted-foreground">This response set no cookies.</p>
{:else}
	<table class="w-full table-fixed border-collapse text-left text-xs">
		<thead>
			<tr class="border-b text-muted-foreground">
				<th class="w-[16%] py-1.5 pr-2 font-medium">Name</th>
				<th class="w-[26%] py-1.5 pr-2 font-medium">Value</th>
				<th class="w-[16%] py-1.5 pr-2 font-medium">Domain / Path</th>
				<th class="w-[16%] py-1.5 pr-2 font-medium">Expires</th>
				<th class="py-1.5 pr-2 font-medium">Flags</th>
				<th class="w-16 py-1.5"><span class="sr-only">Actions</span></th>
			</tr>
		</thead>
		<tbody>
			{#each cookies as cookie, i (i)}
				{@const hidden = !revealed.has(i)}
				<tr class="border-b align-top last:border-b-0">
					<th scope="row" class="break-words py-1.5 pr-2 font-mono font-semibold">{cookie.name}</th>
					<td class="break-all py-1.5 pr-2 font-mono {hidden ? 'text-muted-foreground' : ''}">{hidden ? MASKED_VALUE : cookie.value}</td>
					<td class="break-all py-1.5 pr-2 font-mono">
						{#if cookie.domain}<div>{cookie.domain}</div>{/if}
						<div class="text-muted-foreground">{cookie.path || '(default path)'}</div>
					</td>
					<td class="py-1.5 pr-2">{cookieLifetime(cookie)}</td>
					<td class="py-1.5 pr-2">
						<div class="flex flex-wrap gap-1">
							{#each cookieFlags(cookie) as flag (flag)}
								<span class="rounded bg-muted px-1.5 py-0.5 font-mono text-[10px]">{flag}</span>
							{:else}
								<span class="text-muted-foreground">–</span>
							{/each}
						</div>
					</td>
					<td class="py-0.5 text-right">
						<div class="flex justify-end">
							<Button
								variant="ghost"
								size="icon"
								class="h-7 w-7"
								onclick={() => toggle(i)}
								aria-label={hidden ? `Show value of cookie ${cookie.name}` : `Hide value of cookie ${cookie.name}`}
								aria-pressed={!hidden}
								title={hidden ? 'Show value' : 'Hide value'}
							>
								{#if hidden}<Eye class="h-3.5 w-3.5" />{:else}<EyeOff class="h-3.5 w-3.5" />{/if}
							</Button>
							<Button variant="ghost" size="icon" class="h-7 w-7" onclick={() => copy(cookie)} aria-label={`Copy value of cookie ${cookie.name}`} title="Copy value">
								<Copy class="h-3.5 w-3.5" />
							</Button>
						</div>
					</td>
				</tr>
			{/each}
		</tbody>
	</table>
{/if}
