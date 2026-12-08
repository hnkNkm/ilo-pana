<script lang="ts">
	import HeadersTable from '$lib/components/HeadersTable.svelte';
	import { formatBytes, getStatusColor, methodColorClass } from '$lib/format';
	import { redirectChain, requestBodySummary } from '$lib/response-details';
	import type { LastResult } from '$lib/response-state';

	type ResponseView = Extract<LastResult, { kind: 'response' }>;
	let { resp } = $props<{ resp: ResponseView }>();

	const req = $derived(resp.request);
	const chain = $derived(redirectChain(resp.redirects, resp.status || String(resp.statusCode), resp.url));
</script>

<div class="space-y-4 text-sm">
	<section aria-label="Request line">
		<h3 class="mb-1 text-xs font-semibold uppercase tracking-wide text-muted-foreground">Sent</h3>
		<p class="break-all font-mono text-xs"><span class="font-semibold {methodColorClass(req.method)}">{req.method}</span> {req.url}</p>
	</section>

	{#if resp.redirects.length > 0}
		<section aria-label="Redirect chain">
			<h3 class="mb-1 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
				Redirects ({resp.redirects.length})
			</h3>
			<ol class="space-y-1 font-mono text-xs">
				{#each chain as step, i (i)}
					{@const last = i === chain.length - 1}
					<li class="flex flex-wrap items-baseline gap-x-2">
						<span class="w-4 text-right text-muted-foreground">{i + 1}.</span>
						<span class="rounded px-1.5 py-0.5 {last ? getStatusColor(resp.statusCode) : 'bg-muted'}">{step.status}</span>
						{#if step.method}<span class="font-semibold">{step.method}</span>{/if}
						<span class="break-all">{step.url}</span>
					</li>
				{/each}
			</ol>
		</section>
	{/if}

	<section aria-label="Request headers">
		<h3 class="mb-1 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
			Headers as sent{resp.redirects.length > 0 ? ' (first request)' : ''}
		</h3>
		<HeadersTable headers={req.headers} emptyText="No headers were sent." />
	</section>

	<section aria-label="Request body">
		<h3 class="mb-1 text-xs font-semibold uppercase tracking-wide text-muted-foreground">Body</h3>
		<p class="text-xs text-muted-foreground">{requestBodySummary(req, formatBytes)}</p>
		{#if req.body !== ''}
			<pre class="mt-1 max-h-64 overflow-auto rounded-md border bg-muted/30 p-3 font-mono text-xs leading-relaxed">{req.body}</pre>
		{/if}
	</section>
</div>
