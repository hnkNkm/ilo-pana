<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import Copy from '@lucide/svelte/icons/copy';
	import Eye from '@lucide/svelte/icons/eye';
	import EyeOff from '@lucide/svelte/icons/eye-off';
	import { writeClipboard } from '$lib/app-client';
	import { describeTarget, shownCaptureValue, type CaptureResultInfo, type CaptureTarget } from '$lib/captures';
	import { extractErrorMessage } from '$lib/format';
	import { notify } from '$lib/notify';
	import { isSecretVariable } from '$lib/variables';

	let { captures, capturedTo } = $props<{ captures: CaptureResultInfo[]; capturedTo: CaptureTarget | null }>();

	let revealed = $state<Set<number>>(new Set());

	const succeeded = $derived(captures.filter((c: CaptureResultInfo) => c.ok).length);

	function toggle(index: number) {
		const next = new Set(revealed);
		if (next.has(index)) next.delete(index);
		else next.add(index);
		revealed = next;
	}

	async function copy(c: CaptureResultInfo) {
		try {
			await writeClipboard(c.value);
			notify.success(`Copied ${c.variable}`);
		} catch (e) {
			notify.error(extractErrorMessage(e));
		}
	}
</script>

{#if captures.length === 0}
	<p class="text-sm text-muted-foreground">This request has no capture rules.</p>
{:else}
	<p class="mb-2 text-xs {succeeded === captures.length ? 'text-success' : 'text-warning'}" role="status">
		{succeeded} of {captures.length} captured.
		{#if capturedTo}
			Saved to {describeTarget(capturedTo)}.
		{:else if succeeded > 0}
			The values were not saved (see the message shown when they were sent).
		{/if}
	</p>
	<table class="w-full table-fixed border-collapse text-left text-xs">
		<thead>
			<tr class="border-b text-muted-foreground">
				<th class="w-[22%] py-1.5 pr-2 font-medium">Variable</th>
				<th class="w-[14%] py-1.5 pr-2 font-medium">Result</th>
				<th class="py-1.5 pr-2 font-medium">Value</th>
				<th class="w-16 py-1.5"><span class="sr-only">Actions</span></th>
			</tr>
		</thead>
		<tbody>
			{#each captures as c, i (i)}
				{@const secret = c.ok && isSecretVariable(c.variable)}
				{@const hidden = secret && !revealed.has(i)}
				<tr class="border-b align-top last:border-b-0">
					<th scope="row" class="break-all py-1.5 pr-2 font-mono font-semibold">{c.variable}</th>
					<td class="py-1.5 pr-2 {c.ok ? 'text-success' : 'text-destructive'}">{c.ok ? 'Captured' : 'Failed'}</td>
					<td class="break-all py-1.5 pr-2 font-mono {c.ok ? '' : 'text-muted-foreground'} {hidden ? 'text-muted-foreground' : ''}">
						{c.ok ? shownCaptureValue(c.variable, c.value, revealed.has(i)) : c.message}
					</td>
					<td class="py-0.5 text-right">
						{#if c.ok}
							<div class="flex justify-end">
								{#if secret}
									<Button
										variant="ghost"
										size="icon"
										class="h-7 w-7"
										onclick={() => toggle(i)}
										aria-label={hidden ? `Show value of ${c.variable}` : `Hide value of ${c.variable}`}
										aria-pressed={!hidden}
										title={hidden ? 'Show value' : 'Hide value'}
									>
										{#if hidden}<Eye class="h-3.5 w-3.5" />{:else}<EyeOff class="h-3.5 w-3.5" />{/if}
									</Button>
								{/if}
								<Button variant="ghost" size="icon" class="h-7 w-7" onclick={() => copy(c)} aria-label={`Copy value of ${c.variable}`} title="Copy value">
									<Copy class="h-3.5 w-3.5" />
								</Button>
							</div>
						{/if}
					</td>
				</tr>
			{/each}
		</tbody>
	</table>
{/if}
