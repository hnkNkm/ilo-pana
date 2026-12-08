<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import Copy from '@lucide/svelte/icons/copy';
	import Eye from '@lucide/svelte/icons/eye';
	import EyeOff from '@lucide/svelte/icons/eye-off';
	import { writeClipboard } from '$lib/app-client';
	import { extractErrorMessage } from '$lib/format';
	import { notify } from '$lib/notify';
	import type { HeaderField } from '$lib/response-state';
	import { isSensitiveHeader, MASKED_VALUE } from '$lib/sensitive-headers';

	let { headers, emptyText = 'No headers.' } = $props<{ headers: HeaderField[]; emptyText?: string }>();

	// Sensitive values are hidden until revealed per row. Revealing is a view
	// choice only: the data is the user's own and is never altered.
	let revealed = $state<Set<number>>(new Set());

	function toggle(index: number) {
		const next = new Set(revealed);
		if (next.has(index)) next.delete(index);
		else next.add(index);
		revealed = next;
	}

	async function copy(header: HeaderField) {
		try {
			await writeClipboard(header.value);
			notify.success(`Copied ${header.name}`);
		} catch (e) {
			notify.error(extractErrorMessage(e));
		}
	}
</script>

{#if headers.length === 0}
	<p class="text-sm text-muted-foreground">{emptyText}</p>
{:else}
	<table class="w-full table-fixed border-collapse text-left font-mono text-xs">
		<thead class="sr-only">
			<tr><th>Name</th><th>Value</th><th>Actions</th></tr>
		</thead>
		<tbody>
			{#each headers as header, i (i)}
				{@const secret = isSensitiveHeader(header.name)}
				{@const hidden = secret && !revealed.has(i)}
				<tr class="border-b align-top last:border-b-0">
					<th scope="row" class="w-[34%] break-words py-1.5 pr-3 font-semibold">{header.name}</th>
					<td class="break-all py-1.5 pr-2 {hidden ? 'text-muted-foreground' : ''}" title={secret ? 'Sensitive header' : undefined}>
						{hidden ? MASKED_VALUE : header.value}
					</td>
					<td class="w-16 py-0.5 text-right">
						<div class="flex justify-end">
							{#if secret}
								<Button
									variant="ghost"
									size="icon"
									class="h-7 w-7"
									onclick={() => toggle(i)}
									aria-label={hidden ? `Show value of ${header.name}` : `Hide value of ${header.name}`}
									aria-pressed={!hidden}
									title={hidden ? 'Show value' : 'Hide value'}
								>
									{#if hidden}<Eye class="h-3.5 w-3.5" />{:else}<EyeOff class="h-3.5 w-3.5" />{/if}
								</Button>
							{/if}
							<Button variant="ghost" size="icon" class="h-7 w-7" onclick={() => copy(header)} aria-label={`Copy value of ${header.name}`} title="Copy value">
								<Copy class="h-3.5 w-3.5" />
							</Button>
						</div>
					</td>
				</tr>
			{/each}
		</tbody>
	</table>
{/if}
