// A JSON scanner that re-indents text without parsing it into values.
//
// Pretty-printing through JSON.parse + JSON.stringify loses information that
// matters when inspecting an API: integers beyond 2^53 are rounded, "1.0"
// becomes 1, escapes like \u00e9 are rewritten, duplicate keys disappear. The
// functions here only validate and re-space the original text, so every token
// stays byte-for-byte what the server sent. One pass, no value tree, which
// also keeps 10 MB bodies cheap.

import { escapeHtml } from './format';

export type TokenKind = 'open' | 'close' | 'colon' | 'comma' | 'key' | 'string' | 'number' | 'literal';

/** Deeper documents are not re-indented (indent strings grow with depth). */
export const MAX_DEPTH = 512;

type Ctx = 'o' | 'a';
type Expect = 'value' | 'valueOrEnd' | 'keyOrEnd' | 'key' | 'colon' | 'commaOrEnd' | 'done';

const NUMBER = /-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?/y;

function isWhitespace(c: number): boolean {
	return c === 0x20 || c === 0x0a || c === 0x0d || c === 0x09;
}

/** Index just past the string starting at `start` (which holds the opening quote), or -1 if invalid. */
function scanString(s: string, start: number): number {
	for (let i = start + 1; i < s.length; i++) {
		const c = s.charCodeAt(i);
		if (c === 0x22) return i + 1;
		if (c < 0x20) return -1;
		if (c === 0x5c) {
			i++;
			const e = s.charCodeAt(i);
			if (e === 0x75) {
				// \uXXXX
				for (let k = 1; k <= 4; k++) {
					const h = s.charCodeAt(i + k);
					const hex = (h >= 0x30 && h <= 0x39) || (h >= 0x41 && h <= 0x46) || (h >= 0x61 && h <= 0x66);
					if (!hex) return -1;
				}
				i += 4;
			} else if (!(e === 0x22 || e === 0x5c || e === 0x2f || e === 0x62 || e === 0x66 || e === 0x6e || e === 0x72 || e === 0x74)) {
				return -1;
			}
		}
	}
	return -1;
}

function literalEnd(s: string, i: number): number {
	for (const lit of ['true', 'false', 'null']) {
		if (s.startsWith(lit, i)) {
			const end = i + lit.length;
			const next = s.charCodeAt(end);
			const alnum = (next >= 0x30 && next <= 0x39) || (next >= 0x41 && next <= 0x5a) || (next >= 0x61 && next <= 0x7a);
			return alnum ? -1 : end;
		}
	}
	return -1;
}

/**
 * Validates `s` as exactly one JSON value and reports its tokens in order
 * (kind and [start, end) offsets). Returns false for invalid JSON, in which
 * case tokens already reported must be discarded.
 */
interface JsonErrorSink {
	at: number;
	message: string;
}

function scan(s: string, onToken: (kind: TokenKind, start: number, end: number) => void, error?: JsonErrorSink): boolean {
	const stack: Ctx[] = [];
	let expect: Expect = 'value';
	let i = 0;
	const n = s.length;
	const fail = (at: number, message: string): false => {
		if (error) {
			error.at = at;
			error.message = message;
		}
		return false;
	};

	// A value just ended: what may follow depends on the enclosing container.
	const afterValue = (): Expect => (stack.length === 0 ? 'done' : 'commaOrEnd');

	while (i < n) {
		const c = s.charCodeAt(i);
		if (isWhitespace(c)) {
			i++;
			continue;
		}
		const ch = s[i];

		if (expect === 'done') return fail(i, 'Unexpected content after the end of the JSON value');

		if (expect === 'value' || expect === 'valueOrEnd') {
			if (ch === '{' || ch === '[') {
				if (stack.length >= MAX_DEPTH) return fail(i, 'Nested too deeply');
				stack.push(ch === '{' ? 'o' : 'a');
				onToken('open', i, i + 1);
				expect = ch === '{' ? 'keyOrEnd' : 'valueOrEnd';
				i++;
			} else if (ch === ']' && expect === 'valueOrEnd') {
				stack.pop();
				onToken('close', i, i + 1);
				expect = afterValue();
				i++;
			} else if (ch === '"') {
				const end = scanString(s, i);
				if (end < 0) return fail(i, 'Invalid string');
				onToken('string', i, end);
				expect = afterValue();
				i = end;
			} else if (ch === '-' || (c >= 0x30 && c <= 0x39)) {
				NUMBER.lastIndex = i;
				const m = NUMBER.exec(s);
				if (!m) return fail(i, 'Invalid number');
				const end = i + m[0].length;
				// "01", "1.", "1e" and friends leave a dangling character
				const next = s.charCodeAt(end);
				if ((next >= 0x30 && next <= 0x39) || next === 0x2e || next === 0x65 || next === 0x45 || next === 0x2b || next === 0x2d) return fail(i, 'Invalid number');
				onToken('number', i, end);
				expect = afterValue();
				i = end;
			} else {
				const end = literalEnd(s, i);
				if (end < 0) return fail(i, `Unexpected "${ch}"`);
				onToken('literal', i, end);
				expect = afterValue();
				i = end;
			}
			continue;
		}

		if (expect === 'keyOrEnd' || expect === 'key') {
			if (ch === '}' && expect === 'keyOrEnd') {
				stack.pop();
				onToken('close', i, i + 1);
				expect = afterValue();
				i++;
			} else if (ch === '"') {
				const end = scanString(s, i);
				if (end < 0) return fail(i, 'Invalid string');
				onToken('key', i, end);
				expect = 'colon';
				i = end;
			} else {
				return fail(i, 'Expected a property name in double quotes');
			}
			continue;
		}

		if (expect === 'colon') {
			if (ch !== ':') return fail(i, 'Expected \':\' after the property name');
			onToken('colon', i, i + 1);
			expect = 'value';
			i++;
			continue;
		}

		// commaOrEnd
		const top = stack[stack.length - 1];
		if (ch === ',') {
			onToken('comma', i, i + 1);
			expect = top === 'o' ? 'key' : 'value';
			i++;
		} else if ((ch === '}' && top === 'o') || (ch === ']' && top === 'a')) {
			stack.pop();
			onToken('close', i, i + 1);
			expect = afterValue();
			i++;
		} else {
			return fail(i, 'Expected \',\' or a closing bracket');
		}
	}
	return expect === 'done' || fail(n, n === 0 || s.trim() === '' ? 'Nothing to parse: the text is empty' : 'Unexpected end of input');
}

export function scanJson(s: string, onToken: (kind: TokenKind, start: number, end: number) => void): boolean {
	return scan(s, onToken);
}

export interface JsonError {
	message: string;
	/** Offset of the problem in the text, and its 1-based line and column. */
	offset: number;
	line: number;
	column: number;
}

/** What is wrong with `s` as JSON and where, or null when it is valid JSON. */
export function jsonError(s: string): JsonError | null {
	const sink: JsonErrorSink = { at: 0, message: '' };
	if (scan(s, () => {}, sink)) return null;
	const at = Math.min(sink.at, s.length);
	const before = s.slice(0, at);
	const lastNewline = before.lastIndexOf('\n');
	let line = 1;
	for (let i = before.indexOf('\n'); i >= 0; i = before.indexOf('\n', i + 1)) line++;
	return { message: sink.message, offset: at, line, column: at - lastNewline };
}

const CLASS_BY_KIND: Partial<Record<TokenKind, string>> = {
	key: 'text-info',
	string: 'text-success',
	number: 'text-warning',
};

function literalClass(text: string): string {
	return text === 'null' ? 'text-destructive' : 'text-violet';
}

export interface FormatOptions {
	/** Indent unit, two spaces by default. */
	indent?: string;
	/** 'text' keeps tokens verbatim; 'html' escapes them and wraps them in highlight spans. */
	mode?: 'text' | 'html';
}

/**
 * Re-indents a JSON text, keeping every token exactly as written. Returns
 * null when the text is not valid JSON. In 'html' mode the result is safe for
 * {@html}: every token is HTML-escaped and the only markup is the highlight
 * spans.
 */
export function formatJsonText(raw: string, options: FormatOptions = {}): string | null {
	const unit = options.indent ?? '  ';
	const html = options.mode === 'html';
	const indents: string[] = ['\n'];
	const nl = (depth: number) => (indents[depth] ??= '\n' + unit.repeat(depth));

	const parts: string[] = [];
	let depth = 0;
	let needNewline = false;
	let justOpened = false;

	const ok = scanJson(raw, (kind, start, end) => {
		switch (kind) {
			case 'open':
				if (needNewline) parts.push(nl(depth));
				parts.push(raw[start]);
				depth++;
				needNewline = true;
				justOpened = true;
				return;
			case 'close':
				depth--;
				if (!justOpened) parts.push(nl(depth));
				parts.push(raw[start]);
				needNewline = false;
				justOpened = false;
				return;
			case 'comma':
				parts.push(',');
				needNewline = true;
				justOpened = false;
				return;
			case 'colon':
				parts.push(': ');
				return;
			default: {
				if (needNewline) {
					parts.push(nl(depth));
					needNewline = false;
				}
				justOpened = false;
				const text = raw.slice(start, end);
				if (!html) {
					parts.push(text);
					return;
				}
				const cls = kind === 'literal' ? literalClass(text) : CLASS_BY_KIND[kind];
				parts.push(`<span class="${cls}">${escapeHtml(text)}</span>`);
			}
		}
	});
	return ok ? parts.join('') : null;
}

/**
 * True when the text holds an integer that a JavaScript number cannot
 * represent exactly (the tree view parses with JSON.parse and would show a
 * rounded value). Returns false for invalid JSON.
 */
export function hasLossyNumbers(raw: string): boolean {
	let lossy = false;
	const ok = scanJson(raw, (kind, start, end) => {
		if (lossy || kind !== 'number') return;
		const text = raw.slice(start, end);
		if (/[.eE]/.test(text)) return;
		const digits = text.startsWith('-') ? text.slice(1) : text;
		if (String(Number(digits)) !== digits) lossy = true;
	});
	return ok && lossy;
}

/** Cheap sniff (no parsing): does the body look like a JSON object or array? */
export function looksLikeJson(contentType: string, body: string): boolean {
	if (/[/+]json\b/i.test(contentType)) return true;
	for (let i = 0; i < body.length; i++) {
		const c = body.charCodeAt(i);
		if (isWhitespace(c) || c === 0xfeff) continue;
		return c === 0x7b || c === 0x5b;
	}
	return false;
}
