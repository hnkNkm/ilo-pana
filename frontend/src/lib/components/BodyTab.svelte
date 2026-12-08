<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Select, SelectContent, SelectItem, SelectTrigger } from '$lib/components/ui/select';
	import Plus from '@lucide/svelte/icons/plus';
	import WandSparkles from '@lucide/svelte/icons/wand-sparkles';
	import X from '@lucide/svelte/icons/x';
	import VarField from '$lib/components/VarField.svelte';
	import { BODY_KINDS, kindLabel, type BodyKind } from '$lib/body-types';
	import { beautifyJsonBody, LIVE_CHECK_LIMIT, validateJsonBody } from '$lib/json-body';
	import { notify } from '$lib/notify';
	import { request } from '$lib/state/request.svelte';

	function fileInputId(id: string) {
		return `form-file-input-${id}`;
	}

	function onFileSelect(id: string, input: HTMLInputElement) {
		const file = input.files?.[0];
		if (file) void request.attachFile(id, file);
	}

	const isJson = $derived(request.bodyKind === 'json');
	const checkable = $derived(isJson && request.body.length <= LIVE_CHECK_LIMIT);
	const jsonProblem = $derived(checkable ? validateJsonBody(request.body) : null);

	const placeholders: Record<string, string> = {
		json: '{ "name": "pikachu" }',
		text: 'Plain text',
		xml: '<pokemon name="pikachu"/>',
		html: '<p>Hello</p>',
	};

	function beautify() {
		const result = beautifyJsonBody(request.body);
		if (result.ok) {
			request.body = result.text;
		} else {
			notify.error(result.error ? `Cannot beautify: ${result.error.message} (line ${result.error.line}, column ${result.error.column}).` : 'Cannot beautify this body.');
		}
	}

	function showError() {
		if (!jsonProblem) return;
		const el = document.getElementById('request-body') as HTMLTextAreaElement | null;
		el?.focus();
		el?.setSelectionRange(jsonProblem.offset, Math.min(jsonProblem.offset + 1, request.body.length));
	}
</script>

<div class="space-y-2">
	{#if request.bodyWarn}
		<p class="text-xs text-warning" role="status">{request.bodyWarn}</p>
	{/if}
	<div class="flex flex-wrap items-center gap-2">
		<div class="w-48">
			<Select type="single" value={request.bodyKind} onValueChange={(v) => request.setBodyKind(v as BodyKind)}>
				<SelectTrigger aria-label="Body type">
					<span>{kindLabel(request.bodyKind)}</span>
				</SelectTrigger>
				<SelectContent>
					{#each BODY_KINDS as k (k.kind)}
						<SelectItem value={k.kind}>{k.label}</SelectItem>
					{/each}
				</SelectContent>
			</Select>
		</div>
		{#if isJson}
			<Button variant="outline" size="sm" onclick={beautify} disabled={request.body.trim() === ''} title="Re-indent the JSON body">
				<WandSparkles class="h-4 w-4" aria-hidden="true" /> Beautify
			</Button>
			{#if request.body.trim() !== ''}
				{#if !checkable}
					<p class="text-xs text-muted-foreground">Too large to check while typing.</p>
				{:else if jsonProblem}
					<p class="flex flex-wrap items-center gap-2 text-xs text-warning" role="status">
						<span>Invalid JSON: {jsonProblem.message} (line {jsonProblem.line}, column {jsonProblem.column}).</span>
						<Button variant="ghost" size="sm" class="h-6 px-2 text-xs" onclick={showError}>Go to error</Button>
					</p>
				{:else}
					<p class="text-xs text-success">Valid JSON</p>
				{/if}
			{/if}
		{/if}
	</div>
	{#if request.contentTypeNotice}
		{@const notice = request.contentTypeNotice}
		<div class="flex flex-wrap items-center gap-2 text-xs text-warning" role="status">
			<span>{notice.message}</span>
			{#if request.bodyFormat === 'raw'}
				<Button variant="outline" size="sm" class="h-7 text-xs" onclick={() => request.applyContentType(notice.wanted)}>Use {notice.wanted}</Button>
			{/if}
			<Button variant="ghost" size="sm" class="h-7 text-xs" onclick={() => (request.contentTypeNotice = null)}>Dismiss</Button>
		</div>
	{/if}
	{#if request.bodyKind === 'none'}
		<p class="rounded-md border-2 border-dashed p-4 text-center text-sm text-muted-foreground">This request is sent without a body.</p>
	{:else if request.bodyFormat === 'raw'}
		<VarField
			id="request-body"
			label="Request body"
			placeholder={placeholders[request.bodyKind] ?? ''}
			value={request.body}
			oninput={(v) => (request.body = v)}
			multiline
			fieldClass="min-h-[140px]"
		/>
	{:else}
		<div class="space-y-2">
			{#each request.formFields as f (f.id)}
				<div class="flex flex-wrap gap-2 items-center">
					<Input placeholder="Field name" aria-label="Field name" bind:value={f.key} class="w-40 font-mono text-sm" />
					{#if request.bodyFormat === 'form-data'}
						<div class="w-24">
							<Select type="single" bind:value={f.type}>
								<SelectTrigger aria-label="Field type">
									<span>{f.type === 'file' ? 'File' : 'Text'}</span>
								</SelectTrigger>
								<SelectContent>
									<SelectItem value="text">Text</SelectItem>
									<SelectItem value="file">File</SelectItem>
								</SelectContent>
							</Select>
						</div>
					{/if}
					{#if request.bodyFormat === 'urlencoded' || f.type === 'text'}
						<Input placeholder="Field value" aria-label="Field value" bind:value={f.value} class="flex-1 font-mono text-sm" />
					{:else}
						<div class="flex items-center gap-2 flex-1">
							<input
								type="file"
								id={fileInputId(f.id)}
								class="hidden"
								aria-label={`File for ${f.key || 'field'}`}
								onchange={(e) => onFileSelect(f.id, e.currentTarget)}
							/>
							<Button variant="outline" size="sm" onclick={() => document.getElementById(fileInputId(f.id))?.click()}>
								Choose file
							</Button>
							<span class="text-xs font-mono truncate {f.fileReady ? 'text-muted-foreground' : 'text-warning'}">
								{#if f.fileReady}
									{f.fileName}
								{:else if f.fileName}
									Re-attach file (was {f.fileName})
								{:else}
									No file chosen
								{/if}
							</span>
						</div>
					{/if}
					<Button variant="ghost" size="icon" onclick={() => request.removeFormField(f.id)} aria-label="Remove field">
						<X class="h-4 w-4" />
					</Button>
				</div>
			{/each}
			<Button variant="outline" size="sm" onclick={() => request.addFormField()}>
				<Plus class="h-4 w-4" />
				Add field
			</Button>
		</div>
	{/if}
</div>
