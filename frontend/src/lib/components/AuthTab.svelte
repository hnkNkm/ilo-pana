<script lang="ts">
	import { Input } from '$lib/components/ui/input';
	import { Label } from '$lib/components/ui/label';
	import { Select, SelectContent, SelectItem, SelectTrigger } from '$lib/components/ui/select';
	import { request } from '$lib/state/request.svelte';

	function authPreview(): string {
		if (request.authType === 'basic') {
			return request.authUsername.trim()
				? 'Authorization: Basic ••••••'
				: 'Enter username and password to generate the Authorization header';
		}
		if (request.authType === 'bearer') {
			return request.authToken.trim()
				? 'Authorization: Bearer ••••••'
				: 'Enter a token to generate the Authorization header';
		}
		return '';
	}
</script>

<div class="space-y-2">
	<Label for="auth-type" class="text-sm">Auth Type</Label>
	<Select type="single" bind:value={request.authType}>
		<SelectTrigger id="auth-type" class="w-full">
			<span>{request.authType === 'none' ? 'No Auth' : request.authType === 'basic' ? 'Basic Auth' : 'Bearer Token'}</span>
		</SelectTrigger>
		<SelectContent>
			<SelectItem value="none">No Auth</SelectItem>
			<SelectItem value="basic">Basic Auth</SelectItem>
			<SelectItem value="bearer">Bearer Token</SelectItem>
		</SelectContent>
	</Select>
	{#if request.authType === 'basic'}
		<Input type="text" placeholder="Username" aria-label="Username" bind:value={request.authUsername} class="font-mono" />
		<Input type="password" placeholder="Password" aria-label="Password" bind:value={request.authPassword} class="font-mono" />
	{:else if request.authType === 'bearer'}
		<Input type="password" placeholder="Token" aria-label="Token" bind:value={request.authToken} class="font-mono" />
	{/if}
	{#if request.authNeedsReentry}
		<p class="text-xs text-amber-600 dark:text-amber-400">
			{request.authType === 'basic' ? 'Password' : 'Token'} is not stored with saved or restored requests. Re-enter it to authenticate.
		</p>
	{/if}
	{#if request.authType !== 'none'}
		<div class="rounded-md bg-slate-100 dark:bg-slate-800 px-3 py-2 font-mono text-xs text-slate-600 dark:text-slate-300 break-all">
			{authPreview()}
		</div>
	{/if}
</div>
