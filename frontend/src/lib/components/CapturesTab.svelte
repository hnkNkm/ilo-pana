<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Select, SelectContent, SelectItem, SelectTrigger } from '$lib/components/ui/select';
	import Plus from '@lucide/svelte/icons/plus';
	import Trash2 from '@lucide/svelte/icons/trash-2';
	import { captureProblems, captureTarget, defaultCapture, expressionAfterSourceChange, findSource } from '$lib/captures';
	import { request } from '$lib/state/request.svelte';
	import { app } from '$lib/state/app.svelte';

	// Sources come from the backend, so new ones appear here without UI changes.
	const sources = $derived(app.captureSources);
	const problems = $derived(captureProblems(request.captureRules, sources));
	const target = $derived(captureTarget(request.environment));

	function changeSource(rule: (typeof request.captureRules)[number], source: string) {
		rule.source = source;
		rule.expression = expressionAfterSourceChange(sources, source, rule.expression);
	}
</script>

<p class="text-xs text-muted-foreground">
	Take values from the response and keep them as variables, so a later request can use them as {'{{NAME}}'} (for example a login token).
</p>
<p class="rounded-md border px-3 py-2 text-xs" role="status">
	{#if target.kind === 'environment'}
		Captured values are saved to the environment <span class="font-mono font-semibold">{target.name}</span> on disk and replace variables of the same name.
	{:else}
		No environment is selected, so captured values go into <span class="font-semibold">this request's variables</span>. Select an environment to share them with other requests.
	{/if}
</p>

<div class="space-y-3">
	{#each request.captureRules as rule, i (rule.id)}
		{@const info = findSource(sources, rule.source)}
		{@const problem = problems[i]}
		<div class="space-y-1">
			<div class="flex flex-wrap items-start gap-2">
				<div class="w-40 space-y-1">
					<Input
						placeholder="Variable name"
						aria-label={`Capture variable name ${i + 1}`}
						aria-invalid={problem.variable !== '' && !problem.variable.includes('twice') ? true : undefined}
						aria-describedby={problem.variable ? `capture-var-${rule.id}` : undefined}
						bind:value={rule.variable}
						class="font-mono text-sm"
					/>
				</div>
				<Select type="single" value={rule.source} onValueChange={(v) => typeof v === 'string' && changeSource(rule, v)}>
					<SelectTrigger class="w-40 text-sm" aria-label={`Capture source ${i + 1}`}>
						<span>{info?.label ?? rule.source}</span>
					</SelectTrigger>
					<SelectContent>
						{#each sources as s (s.source)}
							<SelectItem value={s.source}>{s.label}</SelectItem>
						{/each}
					</SelectContent>
				</Select>
				<Input
					placeholder={info?.usesExpression === false ? 'No expression needed' : (info?.expressionHint ?? 'Expression')}
					aria-label={`Capture expression ${i + 1}`}
					aria-describedby={problem.expression ? `capture-expr-${rule.id}` : undefined}
					disabled={info?.usesExpression === false}
					bind:value={rule.expression}
					class="min-w-40 flex-1 font-mono text-sm"
				/>
				<Button variant="outline" size="icon" onclick={() => request.removeCaptureRule(rule.id)} aria-label={`Remove capture ${i + 1}`} title="Remove capture">
					<Trash2 class="h-4 w-4" />
				</Button>
			</div>
			{#if problem.variable}
				<p id={`capture-var-${rule.id}`} class="text-xs text-warning">{problem.variable}</p>
			{/if}
			{#if problem.expression}
				<p id={`capture-expr-${rule.id}`} class="text-xs text-warning">{problem.expression}</p>
			{/if}
			{#if info}
				<p class="text-xs text-muted-foreground">{info.description}</p>
			{/if}
		</div>
	{/each}
</div>
<Button variant="outline" onclick={() => request.addCaptureRule(defaultCapture(sources))} disabled={sources.length === 0} class="w-full">
	<Plus class="mr-2 h-4 w-4" />
	Add Capture
</Button>
{#if sources.length === 0}
	<p class="text-xs text-warning">Capture sources are not loaded yet.</p>
{/if}
