// {{VAR}} handling in the editor: scanning, client-side resolution for the
// preview, tooltips and autocomplete. Mirrors the backend's expander
// (internal/variables): names are [A-Za-z_][A-Za-z0-9_]*, whitespace inside
// the braces is allowed, undefined names stay literal. Pure, no DOM.

export type VariableMap = Record<string, string>;

export interface VariableToken {
	/** Offsets of the whole `{{ NAME }}` in the text: [start, end). */
	start: number;
	end: number;
	name: string;
}

const PATTERN = /\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}/g;

/** Every `{{NAME}}` in text, in order. */
export function scanVariables(text: string): VariableToken[] {
	const tokens: VariableToken[] = [];
	for (const m of text.matchAll(PATTERN)) {
		tokens.push({ start: m.index, end: m.index + m[0].length, name: m[1] });
	}
	return tokens;
}

/** The token covering text offset `index` (start inclusive, end exclusive), if any. */
export function tokenAt(tokens: readonly VariableToken[], index: number): VariableToken | undefined {
	return tokens.find((t) => index >= t.start && index < t.end);
}

/** Request-level variables win over the environment, as in the backend. */
export function mergeVariables(environment: VariableMap, request: VariableMap): VariableMap {
	return { ...environment, ...request };
}

/** The variable map of editor rows: enabled rows with a name, names trimmed. */
export function rowsToVariableMap(rows: ReadonlyArray<{ key: string; value: string; enabled?: boolean }>): VariableMap {
	const map: VariableMap = {};
	for (const row of rows) {
		const key = row.key?.trim();
		if (key && row.enabled !== false) map[key] = row.value ?? '';
	}
	return map;
}

const SECRET_WORDS = new Set([
	'token',
	'secret',
	'password',
	'passwd',
	'pwd',
	'key',
	'apikey',
	'credential',
	'credentials',
	'auth',
	'authorization',
	'bearer',
	'cookie',
	'private',
	'signature',
]);

/** True when a variable's name suggests it holds a secret (TOKEN, db_password, apiKey, ...). */
export function isSecretVariable(name: string): boolean {
	const words = name
		.replace(/([a-z0-9])([A-Z])/g, '$1_$2')
		.toLowerCase()
		.split('_');
	return words.some((w) => SECRET_WORDS.has(w));
}

export const SECRET_PLACEHOLDER = '•••';

export interface Resolved {
	text: string;
	/** Names with no value, in order of first appearance. */
	undefinedNames: string[];
	/** True when at least one value was replaced by SECRET_PLACEHOLDER. */
	masked: boolean;
}

/**
 * Text with defined variables substituted (what would be sent, minus secrets):
 * values of secret-looking variables are replaced by a placeholder. Undefined
 * variables stay as written, like the backend does.
 */
export function resolveVariables(text: string, vars: VariableMap): Resolved {
	const undefinedNames: string[] = [];
	let masked = false;
	const resolved = text.replace(PATTERN, (whole, name: string) => {
		if (!Object.prototype.hasOwnProperty.call(vars, name)) {
			if (!undefinedNames.includes(name)) undefinedNames.push(name);
			return whole;
		}
		if (isSecretVariable(name)) {
			masked = true;
			return SECRET_PLACEHOLDER;
		}
		return vars[name];
	});
	return { text: resolved, undefinedNames, masked };
}

export interface VariableDescription {
	defined: boolean;
	/** The value to show (masked for secrets), '' when undefined. */
	display: string;
}

export function describeVariable(name: string, vars: VariableMap): VariableDescription {
	if (!Object.prototype.hasOwnProperty.call(vars, name)) return { defined: false, display: '' };
	const value = vars[name];
	return { defined: true, display: isSecretVariable(name) ? SECRET_PLACEHOLDER : value };
}

// ---- Autocomplete --------------------------------------------------------------

export interface CompletionContext {
	/** Offset of the `{{` being typed. */
	start: number;
	/** What was typed after the braces. */
	query: string;
}

/** The open `{{prefix` the caret is in, or null. A closed `{{x}}` before the caret does not count. */
export function completionContext(text: string, caret: number): CompletionContext | null {
	const before = text.slice(0, caret);
	const m = /\{\{\s*([A-Za-z0-9_]*)$/.exec(before);
	if (!m) return null;
	return { start: m.index, query: m[1] };
}

/** Names matching the typed query: prefix matches first, then other substrings, each alphabetical. */
export function matchVariableNames(names: readonly string[], query: string, limit = 8): string[] {
	const q = query.toLowerCase();
	const unique = [...new Set(names)].sort((a, b) => a.localeCompare(b));
	const starts = unique.filter((n) => n.toLowerCase().startsWith(q));
	const contains = q ? unique.filter((n) => !n.toLowerCase().startsWith(q) && n.toLowerCase().includes(q)) : [];
	return [...starts, ...contains].slice(0, limit);
}

/**
 * Text and caret after choosing `name`: the typed `{{prefix` becomes
 * `{{name}}`, and braces already following the caret are not doubled.
 */
export function applyCompletion(text: string, caret: number, ctx: CompletionContext, name: string): { text: string; caret: number } {
	const closing = /^\s*\}\}/.exec(text.slice(caret));
	const tail = text.slice(caret + (closing ? closing[0].length : 0));
	const inserted = `{{${name}}}`;
	return { text: text.slice(0, ctx.start) + inserted + tail, caret: ctx.start + inserted.length };
}
