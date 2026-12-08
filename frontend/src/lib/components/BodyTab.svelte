<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { Textarea } from '$lib/components/ui/textarea';
	import { Select, SelectContent, SelectItem, SelectTrigger } from '$lib/components/ui/select';
	import Plus from '@lucide/svelte/icons/plus';
	import X from '@lucide/svelte/icons/x';
	import { request } from '$lib/state/request.svelte';

	function fileInputId(id: string) {
		return `form-file-input-${id}`;
	}

	function onFileSelect(id: string, input: HTMLInputElement) {
		const file = input.files?.[0];
		if (file) void request.attachFile(id, file);
	}
</script>

<div class="space-y-2">
	{#if request.bodyWarn}
		<p class="text-xs text-warning" role="status">{request.bodyWarn}</p>
	{/if}
	<div class="flex flex-wrap gap-2">
		<div class="w-36">
			<Select type="single" bind:value={request.bodyFormat}>
				<SelectTrigger aria-label="Body type">
					<span>{request.bodyFormat === 'raw' ? 'Raw' : request.bodyFormat === 'form-data' ? 'Form-Data' : 'URL Encoded'}</span>
				</SelectTrigger>
				<SelectContent>
					<SelectItem value="raw">Raw</SelectItem>
					<SelectItem value="form-data">Form-Data</SelectItem>
					<SelectItem value="urlencoded">URL Encoded</SelectItem>
				</SelectContent>
			</Select>
		</div>
	</div>
	{#if request.bodyFormat === 'raw'}
		<Textarea
			placeholder="Request body (JSON, XML, etc.)"
			aria-label="Request body"
			bind:value={request.body}
			class="min-h-[140px] font-mono text-sm"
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
