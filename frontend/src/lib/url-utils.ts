// Pure URL/query-string helpers for the request editor. No DOM or Wails
// dependencies, so these are unit-testable in a plain Node environment.

export interface QueryParam {
	key: string;
	value: string;
	enabled: boolean;
}

// Same shape the Go expander accepts: {{NAME}}, spaces allowed inside.
const VARIABLE_TOKEN = /\{\{\s*[a-zA-Z_][a-zA-Z0-9_]*\s*\}\}/g;

/** Percent-encodes a query component but leaves {{VAR}} tokens intact so the backend can expand them. */
function encodeComponent(s: string): string {
	let out = '';
	let last = 0;
	for (const m of s.matchAll(VARIABLE_TOKEN)) {
		out += encodeURIComponent(s.slice(last, m.index)) + m[0];
		last = m.index + m[0].length;
	}
	return out + encodeURIComponent(s.slice(last));
}

/** Decodes a query component ("+" is a space); malformed input is kept as typed. */
function decodeComponent(s: string): string {
	try {
		return decodeURIComponent(s.replace(/\+/g, ' '));
	} catch {
		return s;
	}
}

/** Splits a URL into base (no query/fragment), raw query (no "?") and fragment (with "#"). */
function splitUrl(url: string): { base: string; query: string; fragment: string } {
	const hash = url.indexOf('#');
	const fragment = hash >= 0 ? url.slice(hash) : '';
	const beforeHash = hash >= 0 ? url.slice(0, hash) : url;
	const q = beforeHash.indexOf('?');
	return q >= 0
		? { base: beforeHash.slice(0, q), query: beforeHash.slice(q + 1), fragment }
		: { base: beforeHash, query: '', fragment };
}

/** Splits the query string of a URL into its parameters (values decoded). */
export function parseQueryParams(url: string): QueryParam[] {
	const params: QueryParam[] = [];
	for (const part of splitUrl(url).query.split('&')) {
		if (!part) continue;
		const eq = part.indexOf('=');
		const rawKey = eq >= 0 ? part.slice(0, eq) : part;
		const rawValue = eq >= 0 ? part.slice(eq + 1) : '';
		params.push({ key: decodeComponent(rawKey), value: decodeComponent(rawValue), enabled: true });
	}
	return params;
}

/**
 * Replaces the query of `url` with the enabled parameters (values encoded,
 * {{VAR}} tokens kept verbatim). The fragment, if any, is preserved.
 */
export function buildUrlFromParams(url: string, params: QueryParam[]): string {
	const { base, fragment } = splitUrl(url);
	const parts = params
		.filter((p) => p.enabled && p.key.trim())
		.map((p) => `${encodeComponent(p.key.trim())}=${encodeComponent(p.value)}`);
	return (parts.length ? `${base}?${parts.join('&')}` : base) + fragment;
}

/**
 * Reconciles parameter rows with a URL the user edited by hand. Enabled rows
 * that appear in the URL take the parsed values in order (keeping their row
 * identity); disabled rows and blank in-progress rows are not part of the URL
 * and are left untouched. Extra parsed parameters are appended.
 */
export function mergeParamsFromUrl<T extends QueryParam>(url: string, existing: T[]): Array<T | QueryParam> {
	const parsed = parseQueryParams(url);
	const out: Array<T | QueryParam> = [];
	let next = 0;
	for (const row of existing) {
		if (!row.enabled || !row.key.trim()) {
			out.push(row);
		} else if (next < parsed.length) {
			out.push({ ...row, key: parsed[next].key, value: parsed[next].value });
			next++;
		}
	}
	while (next < parsed.length) out.push(parsed[next++]);
	return out;
}
