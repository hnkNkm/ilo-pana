<script lang="ts">
	import { formatMs, timingSegments, type TimingPhase } from '$lib/response-details';
	import type { TimingInfo } from '$lib/response-state';

	let { timing, redirected = false } = $props<{ timing: TimingInfo; redirected?: boolean }>();

	const segments = $derived(timingSegments(timing));

	const BAR_COLOR: Record<TimingPhase, string> = {
		dns: 'bg-info',
		connect: 'bg-violet',
		tls: 'bg-warning',
		wait: 'bg-primary',
		download: 'bg-success',
	};
</script>

<div class="space-y-3">
	<div
		class="relative h-4 w-full overflow-hidden rounded bg-muted"
		role="img"
		aria-label={`Total ${formatMs(timing.totalMs)}: ${segments.filter((s) => s.ms > 0).map((s) => `${s.label} ${formatMs(s.ms)}`).join(', ')}`}
	>
		{#each segments as seg (seg.phase)}
			{#if seg.ms > 0}
				<div
					class="absolute inset-y-0 min-w-px {BAR_COLOR[seg.phase]}"
					style="left: {seg.offsetPct}%; width: {seg.widthPct}%"
					title="{seg.label}: {formatMs(seg.ms)}"
				></div>
			{/if}
		{/each}
	</div>

	<table class="w-full border-collapse text-left text-sm">
		<thead class="sr-only"><tr><th>Phase</th><th>Duration</th></tr></thead>
		<tbody>
			{#each segments as seg (seg.phase)}
				<tr class="border-b last:border-b-0">
					<th scope="row" class="py-1.5 pr-3 font-normal">
						<span class="mr-2 inline-block h-2.5 w-2.5 rounded-sm align-baseline {BAR_COLOR[seg.phase]} {seg.ms > 0 ? '' : 'opacity-30'}"></span>{seg.label}
					</th>
					<td class="py-1.5 text-right font-mono text-xs {seg.ms > 0 ? '' : 'text-muted-foreground'}">{seg.ms > 0 ? formatMs(seg.ms) : '–'}</td>
				</tr>
			{/each}
			<tr class="border-t-2">
				<th scope="row" class="py-1.5 pr-3 font-semibold">Total</th>
				<td class="py-1.5 text-right font-mono text-xs font-semibold">{formatMs(timing.totalMs)}</td>
			</tr>
		</tbody>
	</table>

	<p class="text-xs text-muted-foreground">
		Phases that did not happen (a reused connection, an IP address, plain HTTP) show a dash.
		{#if redirected}
			With redirects, the wait includes the time spent following them.
		{/if}
	</p>
</div>
