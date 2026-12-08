import { describe, expect, it } from 'vitest';
import { isCancelledError, btoaUtf8, escapeHtml, extractErrorMessage, formatBytes, formatJson, utf8ByteLength, getStatusColor, methodColorClass } from './format';

describe('escapeHtml', () => {
	it('escapes &, < and >', () => {
		expect(escapeHtml('<script>&"quote"</script>')).toBe('&lt;script&gt;&amp;"quote"&lt;/script&gt;');
	});
});

describe('formatJson', () => {
	it('returns empty string for empty input', () => {
		expect(formatJson('')).toBe('');
	});

	it('escapes non-JSON input', () => {
		expect(formatJson('<html>')).toBe('&lt;html&gt;');
	});

	it('highlights JSON keys and values', () => {
		const out = formatJson('{"a": 1, "b": "x"}');
		expect(out).toContain('text-info');
		expect(out).toContain('text-success');
		expect(out).toContain('text-warning');
		expect(out).not.toContain('<script>');
	});

	it('escapes untrusted content inside JSON strings', () => {
		const out = formatJson('{"k": "<img onerror=alert(1)>"}');
		expect(out).not.toContain('<img');
	});
});

describe('formatJson output is safe for {@html}', () => {
	// The only markup formatJson may emit is its own highlight spans.
	const withoutHighlightSpans = (html: string) => html.replace(/<span class="text-[a-z]+">/g, '').replace(/<\/span>/g, '');

	const hostile = [
		'{"a": "<img src=x onerror=alert(1)>"}',
		'{"<script>alert(1)</script>": 1}',
		'{"k": "</span><img src=x onerror=alert(1)>"}',
		'{"k": "\\u003cimg src=x onerror=alert(1)\\u003e"}',
		'{"a": ["<svg/onload=alert(1)>", {"b": "x\\": <b>y</b>"}]}',
		'<html><body onload="alert(1)"><script>alert(1)</script></body></html>',
		'[1, "&lt;b&gt;", "&<>"]',
	];

	it('leaves no raw angle bracket from the response in the output', () => {
		for (const body of hostile) {
			const out = withoutHighlightSpans(formatJson(body));
			expect(out, body).not.toContain('<');
			expect(out, body).not.toContain('>');
		}
	});

	it('renders HTML bodies and JSON string values as text', () => {
		expect(formatJson('<img src=x onerror=alert(1)>')).toBe('&lt;img src=x onerror=alert(1)&gt;');
		const out = formatJson('{"a": "<img src=x onerror=alert(1)>"}');
		expect(out).toContain('&lt;img src=x onerror=alert(1)&gt;');
		expect(out).not.toContain('<img');
	});

	it('escapes ampersands so entities in the response are shown literally', () => {
		expect(formatJson('{"a": "&lt;b&gt;"}')).toContain('&amp;lt;b&amp;gt;');
	});
});

describe('isCancelledError', () => {
	it('recognises the backend cancellation message in any error shape', () => {
		expect(isCancelledError('request cancelled')).toBe(true);
		expect(isCancelledError(new Error('request cancelled'))).toBe(true);
		expect(isCancelledError({ message: ' request cancelled ' })).toBe(true);
		expect(isCancelledError('request failed: context deadline exceeded')).toBe(false);
		expect(isCancelledError('request cancelled by peer')).toBe(false);
	});
});

describe('formatBytes', () => {
	it('formats sizes', () => {
		expect(formatBytes(0)).toBe('0 B');
		expect(formatBytes(1024)).toBe('1 KB');
		expect(formatBytes(1536)).toBe('1.5 KB');
		expect(formatBytes(1048576)).toBe('1 MB');
	});
});

describe('getStatusColor', () => {
	it('maps status classes', () => {
		expect(getStatusColor(200)).toContain('bg-success');
		expect(getStatusColor(301)).toContain('bg-info');
		expect(getStatusColor(404)).toContain('bg-warning');
		expect(getStatusColor(500)).toContain('bg-destructive');
		expect(getStatusColor(100)).toContain('bg-muted');
	});
});

describe('extractErrorMessage', () => {
	it('handles Error, string, message-object and unknown', () => {
		expect(extractErrorMessage(new Error('boom'))).toBe('boom');
		expect(extractErrorMessage('raw')).toBe('raw');
		expect(extractErrorMessage({ message: 'obj' })).toBe('obj');
		expect(extractErrorMessage(42)).toBe('An unknown error occurred');
	});
});

describe('btoaUtf8', () => {
	it('encodes UTF-8 strings', () => {
		expect(btoaUtf8('user:päss')).toBe('dXNlcjpww6Rzcw==');
	});
});

describe('methodColorClass', () => {
	it('maps methods to colors', () => {
		expect(methodColorClass('GET')).toBe('text-method-get');
		expect(methodColorClass('POST')).toBe('text-method-post');
		expect(methodColorClass('PUT')).toBe('text-method-put');
		expect(methodColorClass('DELETE')).toBe('text-method-delete');
		expect(methodColorClass('PATCH')).toBe('text-method-patch');
		expect(methodColorClass('OPTIONS')).toBe('text-muted-foreground');
	});
});

describe('utf8ByteLength', () => {
	it('counts bytes, not UTF-16 characters', () => {
		expect(utf8ByteLength('')).toBe(0);
		expect(utf8ByteLength('abc')).toBe(3);
		expect(utf8ByteLength('é')).toBe(2);
		expect(utf8ByteLength('日本語')).toBe(9);
		expect(utf8ByteLength('😀')).toBe(4);
	});

	it('matches TextEncoder, including lone surrogates', () => {
		const samples = ['{"name":"ポケモン","emoji":"😀🎉"}', 'a\ud800b', '\udc00', 'x\ud83d', 'mixed é日😀\n'];
		for (const s of samples) expect(utf8ByteLength(s)).toBe(new TextEncoder().encode(s).length);
	});
});
