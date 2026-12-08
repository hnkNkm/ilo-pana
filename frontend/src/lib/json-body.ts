// JSON request bodies may contain {{VAR}} placeholders, which are not JSON
// until they are expanded: {"id": {{ID}}}. Validation and beautifying here
// accept them.

import { formatJsonText, jsonError, type JsonError } from './json-format';
import { scanVariables } from './variables';

/** Bodies above this are not checked on every keystroke. */
export const LIVE_CHECK_LIMIT = 1_000_000;

/**
 * What is wrong with a JSON body, or null when it is fine (or empty).
 * Each placeholder stands in as `null` padded to its own length, so reported
 * lines and columns still point into the text as written.
 */
export function validateJsonBody(text: string): JsonError | null {
	if (text.trim() === '') return null;
	const tokens = scanVariables(text);
	if (tokens.length === 0) return jsonError(text);
	let out = '';
	let pos = 0;
	for (const t of tokens) {
		out += text.slice(pos, t.start) + 'null'.padEnd(t.end - t.start, ' ');
		pos = t.end;
	}
	return jsonError(out + text.slice(pos));
}

export type BeautifyResult = { ok: true; text: string } | { ok: false; error: JsonError | null };

const SENTINEL = /0\.1e9\d{8}/;

/** Re-indents a JSON body with two spaces, leaving every token and placeholder exactly as written. */
export function beautifyJsonBody(text: string): BeautifyResult {
	const error = validateJsonBody(text);
	if (error) return { ok: false, error };
	if (text.trim() === '') return { ok: true, text };
	const tokens = scanVariables(text);
	if (tokens.length === 0) {
		const formatted = formatJsonText(text, { indent: '  ' });
		return formatted === null ? { ok: false, error: null } : { ok: true, text: formatted };
	}
	// Placeholders become unique numbers so they survive formatting (inside strings as well), then come back.
	if (SENTINEL.test(text)) return { ok: false, error: null };
	let swapped = '';
	let pos = 0;
	tokens.forEach((t, i) => {
		swapped += text.slice(pos, t.start) + `0.1e${900000000 + i}`;
		pos = t.end;
	});
	swapped += text.slice(pos);
	let formatted = formatJsonText(swapped, { indent: '  ' });
	if (formatted === null) return { ok: false, error: null };
	formatted = formatted.replace(/0\.1e9(\d{8})/g, (_, n: string) => text.slice(tokens[Number(n)].start, tokens[Number(n)].end));
	return { ok: true, text: formatted };
}
