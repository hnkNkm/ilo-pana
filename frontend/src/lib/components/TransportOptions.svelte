<script lang="ts">
	import { Checkbox } from '$lib/components/ui/checkbox';
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import ShieldAlert from '@lucide/svelte/icons/shield-alert';
	import { MAX_REDIRECTS_MAX, MAX_REDIRECTS_MIN } from '$lib/request-rules';
	import { request } from '$lib/state/request.svelte';
</script>

<div class="flex flex-wrap items-center gap-x-4 gap-y-2" role="group" aria-label="Connection options">
	<div class="flex items-center gap-2">
		<Checkbox
			id="verify-tls"
			checked={!request.insecure}
			onCheckedChange={(checked) => (request.insecure = checked !== true)}
		/>
		<Label for="verify-tls" class="cursor-pointer whitespace-nowrap text-sm" title="Check the server's TLS certificate. Turn off only for servers you trust, such as a local development server with a self-signed certificate.">Verify TLS</Label>
		{#if request.insecure}
			<span class="flex items-center gap-1 whitespace-nowrap text-xs text-warning" role="status">
				<ShieldAlert class="h-3.5 w-3.5" /> Certificates are not checked
			</span>
		{/if}
	</div>
	<div class="flex items-center gap-2">
		<Checkbox id="follow-redirects" bind:checked={request.followRedirects} />
		<Label for="follow-redirects" class="cursor-pointer whitespace-nowrap text-sm" title="Follow 3xx redirects. When off, the redirect response itself is shown.">Follow redirects</Label>
		<Label for="max-redirects" class="whitespace-nowrap text-sm text-muted-foreground">max</Label>
		<Input
			id="max-redirects"
			type="number"
			min={MAX_REDIRECTS_MIN}
			max={MAX_REDIRECTS_MAX}
			bind:value={request.maxRedirects}
			disabled={!request.followRedirects}
			class="h-8 w-16 text-right font-mono"
		/>
		{#if request.followRedirects && request.maxRedirects !== request.effectiveMaxRedirects}
			<span class="whitespace-nowrap text-xs text-warning">Will be sent as {request.effectiveMaxRedirects}</span>
		{/if}
	</div>
</div>
