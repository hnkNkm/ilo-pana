import { describe, expect, it } from 'vitest';
import { applyError, CANCELLED_RESULT, displayBody, downloadInfo, mediaType, EMPTY_BODY_PLACEHOLDER, NO_RESULT, responseResult } from './response-state';

const data = {
	statusCode: 204,
	status: '204 No Content',
	proto: 'HTTP/1.1',
	url: 'https://e.com/x',
	elapsedMs: 12,
	body: '',
	sizeBytes: 0,
	truncated: false,
	isBinary: false,
	contentType: 'text/plain; charset=utf-8',
	timing: { dnsMs: 1, connectMs: 2, tlsMs: 3, firstByteMs: 10, downloadMs: 2, totalMs: 12 },
	request: { method: 'GET', url: 'https://e.com/x', headers: [{ name: 'Accept', value: '*/*' }], bodySize: 0, body: '', bodyIsBinary: false },
	redirects: [{ method: 'GET', url: 'https://e.com/old', statusCode: 301 }],
	cookies: [],
	headers: [
		{ name: 'Content-Type', value: 'text/plain; charset=utf-8' },
		{ name: 'Set-Cookie', value: 'a=1' },
		{ name: 'Set-Cookie', value: 'b=2' },
	],
};

describe('responseResult', () => {
	it('keeps the raw body, even when empty', () => {
		const r = responseResult(data, []);
		expect(r).toMatchObject({ kind: 'response', statusCode: 204, elapsedMs: 12, body: '' });
	});

	it('keeps status text, protocol, final URL and size, and carries its own assertion results', () => {
		const r = responseResult(data, []);
		expect(r).toMatchObject({ status: '204 No Content', proto: 'HTTP/1.1', url: 'https://e.com/x', sizeBytes: 0, truncated: false, isBinary: false, bodyBase64: '', warning: '' });
		expect(r.kind === 'response' && r.assertionResults).toEqual([]);
	});

	it('keeps repeated headers as separate fields, in order and unmasked', () => {
		const r = responseResult(data, []);
		expect(r.kind === 'response' && r.headers.map((h) => `${h.name}=${h.value}`)).toEqual([
			'Content-Type=text/plain; charset=utf-8',
			'Set-Cookie=a=1',
			'Set-Cookie=b=2',
		]);
	});

	it('carries timing, the sent request, redirects and cookies', () => {
		const r = responseResult(data, []);
		expect(r).toMatchObject({ timing: { totalMs: 12 }, request: { method: 'GET' }, redirects: [{ statusCode: 301 }], cookies: [] });
	});

	it('carries binary bodies and warnings from the backend', () => {
		const r = responseResult({ ...data, isBinary: true, bodyBase64: 'AQID', sizeBytes: 3, truncated: true, warning: 'undefined variables: X' }, []);
		expect(r).toMatchObject({ isBinary: true, bodyBase64: 'AQID', sizeBytes: 3, truncated: true, warning: 'undefined variables: X' });
	});
});

describe('applyError', () => {
	it('a new error replaces the previous response entirely', () => {
		const prev = responseResult({ ...data, body: 'old' }, []);
		expect(applyError(prev, 'boom')).toEqual({ kind: 'error', message: 'boom' });
	});

	it('an empty message dismisses an error but keeps a response', () => {
		expect(applyError({ kind: 'error', message: 'x' }, '')).toBe(NO_RESULT);
		const resp = responseResult(data, []);
		expect(applyError(resp, '')).toBe(resp);
	});
});

describe('cancelled state', () => {
	it('is neutral: a later empty error message keeps it, a real error replaces it', () => {
		expect(applyError(CANCELLED_RESULT, '')).toBe(CANCELLED_RESULT);
		expect(applyError(CANCELLED_RESULT, 'boom')).toEqual({ kind: 'error', message: 'boom' });
	});
});

describe('displayBody', () => {
	it('shows a placeholder only for an empty body', () => {
		expect(displayBody('')).toBe(EMPTY_BODY_PLACEHOLDER);
		expect(displayBody('{}')).toBe('{}');
		expect(displayBody(EMPTY_BODY_PLACEHOLDER)).toBe(EMPTY_BODY_PLACEHOLDER);
	});
});

describe('mediaType', () => {
	it('drops parameters and lower-cases', () => {
		expect(mediaType('Application/JSON; charset=utf-8')).toBe('application/json');
		expect(mediaType('text/html')).toBe('text/html');
		expect(mediaType('')).toBe('');
		expect(mediaType(undefined)).toBe('');
	});

	it('is part of the response result', () => {
		const r = responseResult(data, []);
		expect(r.kind === 'response' && r.contentType).toBe('text/plain');
	});
});

describe('downloadInfo', () => {
	it('picks an extension from the media type, defaulting to text', () => {
		expect(downloadInfo('application/json').extension).toBe('json');
		expect(downloadInfo('application/problem+json').extension).toBe('json');
		expect(downloadInfo('text/html').extension).toBe('html');
		expect(downloadInfo('application/atom+xml')).toEqual({ extension: 'xml', mime: 'application/xml' });
		expect(downloadInfo('')).toEqual({ extension: 'txt', mime: 'text/plain' });
		expect(downloadInfo('application/octet-stream').extension).toBe('txt');
	});

	it('knows common binary types and falls back to .bin for unknown binary content', () => {
		expect(downloadInfo('image/png', true)).toEqual({ extension: 'png', mime: 'image/png' });
		expect(downloadInfo('image/svg+xml')).toEqual({ extension: 'svg', mime: 'image/svg+xml' });
		expect(downloadInfo('application/pdf', true).extension).toBe('pdf');
		expect(downloadInfo('application/octet-stream', true)).toEqual({ extension: 'bin', mime: 'application/octet-stream' });
		expect(downloadInfo('', true).extension).toBe('bin');
	});
});
