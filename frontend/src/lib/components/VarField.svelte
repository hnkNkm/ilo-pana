<script lang="ts">
	import { tick } from 'svelte';
	import { app } from '$lib/state/app.svelte';
	import { applyCompletion, completionContext, matchVariableNames, scanVariables, tokenAt } from '$lib/variables';
	import { charIndexAt, charLeft, OVERLAY_LIMIT, overlaySegments, tokenTooltip } from '$lib/var-field';

	// A text field that understands {{VAR}}: variables are coloured (defined or
	// undefined) by an overlay behind transparent text, hovering or placing the
	// caret in one explains it, and typing "{{" offers the known names.
	let {
		value,
		oninput,
		label,
		id,
		placeholder = '',
		multiline = false,
		mono = true,
		class: className = '',
		fieldClass: extraFieldClass = '',
		onkeydown,
		onfocus,
		onblur,
		completing = $bindable(false),
		attrs = {},
	} = $props<{
		value: string;
		oninput: (value: string) => void;
		/** Accessible name. */
		label: string;
		id?: string;
		placeholder?: string;
		multiline?: boolean;
		mono?: boolean;
		class?: string;
		/** Extra classes for the text field itself (e.g. a minimum height). */
		fieldClass?: string;
		/** Called for keys the variable list did not take. */
		onkeydown?: (e: KeyboardEvent) => void;
		onfocus?: (e: FocusEvent) => void;
		onblur?: (e: FocusEvent) => void;
		/** True while the variable list is open. */
		completing?: boolean;
		/** Extra attributes for the field (e.g. the URL bar's own combobox wiring). */
		attrs?: Record<string, unknown>;
	}>();

	const uid = $props.id();
	const listId = `${uid}-vars`;
	const tipId = `${uid}-tip`;

	let field = $state<HTMLInputElement | HTMLTextAreaElement | null>(null);
	let backdrop = $state<HTMLElement | null>(null);
	let caret = $state(0);
	let focused = $state(false);
	let dismissed = $state(false);
	let highlighted = $state(0);
	let hoverIndex = $state<number | null>(null);
	let charWidth = 0;

	const tokens = $derived(scanVariables(value));
	const overlayOn = $derived(tokens.length > 0 && value.length <= OVERLAY_LIMIT);
	const segments = $derived(overlayOn ? overlaySegments(value, app.variables, tokens) : []);

	const context = $derived(focused && !dismissed ? completionContext(value, caret) : null);
	const matches = $derived(context ? matchVariableNames(app.variableNames, context.query) : []);
	const open = $derived(matches.length > 0);
	const active = $derived(Math.min(highlighted, Math.max(0, matches.length - 1)));

	$effect(() => {
		completing = open;
	});

	// The token being explained: under the pointer, else under the caret.
	const tipToken = $derived.by(() => {
		if (!overlayOn) return undefined;
		if (hoverIndex !== null) return tokenAt(tokens, hoverIndex);
		return focused && field && field.selectionStart === field.selectionEnd ? tokenAt(tokens, caret) ?? (caret > 0 ? tokenAt(tokens, caret - 1) : undefined) : undefined;
	});
	const tip = $derived(tipToken ? tokenTooltip(tipToken.name, app.variables) : '');

	function metrics() {
		if (!field) return null;
		const style = getComputedStyle(field);
		if (!charWidth) {
			const ctx = document.createElement('canvas').getContext('2d');
			if (ctx) {
				ctx.font = style.font;
				charWidth = ctx.measureText('M').width;
			}
		}
		return { charWidth, paddingLeft: parseFloat(style.paddingLeft) + parseFloat(style.borderLeftWidth), scrollLeft: field.scrollLeft };
	}

	function syncScroll() {
		if (!field || !backdrop) return;
		backdrop.scrollLeft = field.scrollLeft;
		backdrop.scrollTop = field.scrollTop;
	}

	function updateCaret() {
		if (field) caret = field.selectionStart ?? 0;
	}

	function onInput(e: Event & { currentTarget: HTMLInputElement | HTMLTextAreaElement }) {
		dismissed = false;
		highlighted = 0;
		oninput(e.currentTarget.value);
		updateCaret();
		syncScroll();
	}

	function onMove(e: MouseEvent) {
		// Positions are exact only for single-line monospace fields.
		if (multiline || !mono || !overlayOn || !field) return;
		const m = metrics();
		if (!m) return;
		hoverIndex = charIndexAt(e.clientX - field.getBoundingClientRect().left, m);
	}

	async function choose(name: string) {
		if (!context || !field) return;
		const next = applyCompletion(value, caret, context, name);
		oninput(next.text);
		await tick();
		field.focus();
		field.setSelectionRange(next.caret, next.caret);
		caret = next.caret;
		highlighted = 0;
	}

	function handleKeydown(e: KeyboardEvent) {
		if (open && !e.isComposing) {
			if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
				e.preventDefault();
				highlighted = (active + (e.key === 'ArrowDown' ? 1 : -1) + matches.length) % matches.length;
				return;
			}
			if ((e.key === 'Enter' || e.key === 'Tab') && !e.shiftKey && !e.metaKey && !e.ctrlKey) {
				e.preventDefault();
				void choose(matches[active]);
				return;
			}
			if (e.key === 'Escape') {
				// closes the list first; it must not also cancel a request
				e.preventDefault();
				e.stopPropagation();
				dismissed = true;
				return;
			}
		}
		onkeydown?.(e);
	}

	// The tooltip sits under the token; in the right half of the field it is right-aligned so it stays inside.
	const tipPlace = $derived.by(() => {
		if (!tipToken || multiline || !mono || !field) return 'left: 0';
		const m = metrics();
		const left = m ? Math.max(0, charLeft(tipToken.start, m)) : 0;
		return left > field.clientWidth / 2 ? 'right: 0' : `left: ${left}px`;
	});

	const textClass = 'px-3 text-base md:text-sm';
	const fieldClass = $derived(
		`relative z-10 block w-full min-w-0 rounded-md border border-input bg-transparent shadow-xs outline-none transition-[color,box-shadow] placeholder:text-muted-foreground selection:bg-info/30 focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 ${textClass} ${mono ? 'font-mono' : ''} ${multiline ? 'field-sizing-content min-h-16 py-2' : 'h-9 py-1'} ${overlayOn ? 'text-transparent caret-foreground' : ''} ${extraFieldClass}`
	);
	const backdropClass = $derived(
		`pointer-events-none absolute inset-0 z-0 overflow-hidden rounded-md border border-transparent ${textClass} ${mono ? 'font-mono' : ''} ${multiline ? 'whitespace-pre-wrap break-words py-2' : 'whitespace-pre py-1 leading-[1.4]'}`
	);
</script>

<div class="relative isolate min-w-0 rounded-md bg-background dark:bg-input/30 {className}">
	{#if overlayOn}
		<div bind:this={backdrop} class={backdropClass} aria-hidden="true">{#each segments as seg, i (i)}{#if seg.kind === 'plain'}<span>{seg.text}</span>{:else if seg.kind === 'defined'}<span class="text-info">{seg.text}</span>{:else}<span class="text-warning underline decoration-dotted underline-offset-2">{seg.text}</span>{/if}{/each}</div>
	{/if}
	{#if multiline}
		<textarea
			bind:this={field}
			{id}
			{value}
			{placeholder}
			aria-label={label}
			aria-describedby={tip ? tipId : undefined}
			spellcheck="false"
			class={fieldClass}
			oninput={onInput}
			onkeydown={handleKeydown}
			onkeyup={updateCaret}
			onclick={updateCaret}
			onscroll={syncScroll}
			onfocus={(e) => {
				focused = true;
				updateCaret();
				onfocus?.(e);
			}}
			onblur={(e) => {
				focused = false;
				hoverIndex = null;
				onblur?.(e);
			}}
			onmousemove={onMove}
			onmouseleave={() => (hoverIndex = null)}
			{...attrs}
		></textarea>
	{:else}
		<input
			bind:this={field}
			{id}
			{value}
			{placeholder}
			type="text"
			autocomplete="off"
			spellcheck="false"
			aria-label={label}
			aria-describedby={tip ? tipId : undefined}
			class={fieldClass}
			oninput={onInput}
			onkeydown={handleKeydown}
			onkeyup={updateCaret}
			onclick={updateCaret}
			onscroll={syncScroll}
			onfocus={(e) => {
				focused = true;
				updateCaret();
				onfocus?.(e);
			}}
			onblur={(e) => {
				focused = false;
				hoverIndex = null;
				onblur?.(e);
			}}
			onmousemove={onMove}
			onmouseleave={() => (hoverIndex = null)}
			{...open ? { role: 'combobox', 'aria-expanded': true, 'aria-controls': listId, 'aria-autocomplete': 'list', 'aria-activedescendant': `${listId}-${active}` } : attrs}
		/>
	{/if}

	{#if tip}
		<div
			id={tipId}
			role="tooltip"
			class="pointer-events-none absolute top-full z-40 mt-1 w-max max-w-full rounded-md border bg-popover px-2 py-1 font-mono text-xs shadow-md {tipToken && app.variables[tipToken.name] === undefined ? 'text-warning' : 'text-popover-foreground'}"
			style={tipPlace}
		>
			{tip}
		</div>
	{/if}

	{#if open}
		<ul
			id={listId}
			role="listbox"
			aria-label="Variables"
			class="absolute inset-x-0 top-full z-50 mt-1 max-h-56 overflow-auto rounded-md border bg-popover py-1 text-popover-foreground shadow-md"
		>
			{#each matches as name, i (name)}
				<!-- mousedown keeps focus in the field so blur does not close the list first -->
				<li
					id={`${listId}-${i}`}
					role="option"
					aria-selected={i === active}
					class="flex cursor-pointer items-baseline justify-between gap-3 px-3 py-1.5 font-mono text-xs {i === active ? 'bg-accent text-accent-foreground' : ''}"
					onmousedown={(e) => {
						e.preventDefault();
						void choose(name);
					}}
				>
					<span>{name}</span>
					<span class="truncate text-muted-foreground">{tokenTooltip(name, app.variables).split(' = ')[1] ?? ''}</span>
				</li>
			{/each}
		</ul>
	{/if}
</div>
