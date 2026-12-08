import { describe, expect, it } from 'vitest';
import { isCancelledError, btoaUtf8, escapeHtml, extractErrorMessage, formatBytes, utf8ByteLength, getStatusColor, methodColorClass } from './format';

describe('escapeHtml', () => {
	it('escapes &, < and >', () => {
		expect(escapeHtml('<script>&"quote"</script>')).toBe('&lt;script&gt;&amp;"quote"&lt;/script&gt;');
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
