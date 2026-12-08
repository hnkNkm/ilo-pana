// Pure formatting and helper functions for the GUI. No DOM, localStorage or
// Wails dependencies, so these are unit-testable in a plain Node environment.

/** Escapes &, <, > for safe interpolation into HTML text. */
export function escapeHtml(s: string): string {
	return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

/**
 * Pretty-prints a JSON string with simple syntax highlighting.
 * Output is HTML-escaped first so untrusted response content cannot inject
 * elements/scripts; the {@html} sink receives escaped text only.
 */
export function formatJson(json: string): string {
	if (!json) return '';
	try {
		const parsed = JSON.parse(json);
		const formatted = JSON.stringify(parsed, null, 2);
		const escaped = escapeHtml(formatted);
		return escaped
			.replace(/"([^"]+)":/g, '<span class="text-info">"$1"</span>:')
			.replace(/:\s*"([^"]*)"/g, ': <span class="text-success">"$1"</span>')
			.replace(/:\s*(-?\d+\.?\d*)/g, ': <span class="text-warning">$1</span>')
			.replace(/:\s*(true|false)/g, ': <span class="text-violet">$1</span>')
			.replace(/:\s*(null)/g, ': <span class="text-destructive">$1</span>');
	} catch {
		return escapeHtml(json);
	}
}

/** Human-readable byte size, e.g. "457.57 KB". */
export function formatBytes(bytes: number): string {
	if (bytes === 0) return '0 B';
	const k = 1024;
	const sizes = ['B', 'KB', 'MB', 'GB'];
	const i = Math.floor(Math.log(bytes) / Math.log(k));
	return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i];
}

/**
 * UTF-8 byte length of a string (what the server sent), without allocating an
 * encoded copy. Lone surrogates count as U+FFFD (3 bytes), like TextEncoder.
 */
export function utf8ByteLength(s: string): number {
	let bytes = 0;
	for (let i = 0; i < s.length; i++) {
		const c = s.charCodeAt(i);
		if (c < 0x80) bytes += 1;
		else if (c < 0x800) bytes += 2;
		else if (c >= 0xd800 && c <= 0xdbff && i + 1 < s.length && (s.charCodeAt(i + 1) & 0xfc00) === 0xdc00) {
			bytes += 4;
			i++;
		} else bytes += 3;
	}
	return bytes;
}

/** Tailwind classes for an HTTP status pill (semantic tokens: AA contrast in both themes). */
export function getStatusColor(status: number): string {
	if (status >= 200 && status < 300) return 'bg-success text-success-foreground font-semibold';
	if (status >= 300 && status < 400) return 'bg-info text-info-foreground font-semibold';
	if (status >= 400 && status < 500) return 'bg-warning text-warning-foreground font-semibold';
	if (status >= 500) return 'bg-destructive text-destructive-foreground font-semibold';
	return 'bg-muted text-muted-foreground font-semibold';
}

/** Normalizes unknown error shapes (Wails rejection, Error, string) to text. */
export function extractErrorMessage(err: unknown): string {
	if (err instanceof Error) return err.message;
	if (typeof err === 'string') return err;
	if (err && typeof err === 'object' && 'message' in err && typeof (err as { message: unknown }).message === 'string') {
		return (err as { message: string }).message;
	}
	return 'An unknown error occurred';
}

/** The message the backend uses when a request was aborted with CancelRequest. */
export const REQUEST_CANCELLED_MESSAGE = 'request cancelled';

/** True when an error from the backend means "the user cancelled this request". */
export function isCancelledError(err: unknown): boolean {
	return extractErrorMessage(err).trim() === REQUEST_CANCELLED_MESSAGE;
}

/** Base64-encodes a UTF-8 string (for Basic auth). */
export function btoaUtf8(s: string): string {
	let binary = '';
	for (const byte of new TextEncoder().encode(s)) binary += String.fromCharCode(byte);
	return btoa(binary);
}

/** Tailwind text color class for an HTTP method (used across panels). */
export function methodColorClass(method: string): string {
	switch (method) {
		case 'GET':
			return 'text-method-get';
		case 'POST':
			return 'text-method-post';
		case 'PUT':
			return 'text-method-put';
		case 'PATCH':
			return 'text-method-patch';
		case 'DELETE':
			return 'text-method-delete';
		default:
			return 'text-muted-foreground';
	}
}
