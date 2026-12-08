import { describe, expect, it } from 'vitest';
import { applyError, CANCELLED_RESULT, displayBody, downloadInfo, mediaType, EMPTY_BODY_PLACEHOLDER, NO_RESULT, responseResult } from './response-state';

const data = { statusCode: 204, elapsedMs: 12, body: '', headers: { 'Content-Type': 'text/plain', 'X-A': '1' } };

describe('responseResult', () => {
	it('keeps the raw body, even when empty', () => {
		const r = responseResult(data, []);
		expect(r).toMatchObject({ kind: 'response', statusCode: 204, elapsedMs: 12, body: '' });
	});

	it('formats headers one per line and carries its own assertion results', () => {
		const r = responseResult(data, []);
		expect(r.kind === 'response' && r.headers).toBe('Content-Type: text/plain\nX-A: 1');
		expect(r.kind === 'response' && r.assertionResults).toEqual([]);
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
	it('reads Content-Type case-insensitively and drops parameters', () => {
		expect(mediaType({ 'content-type': 'Application/JSON; charset=utf-8' })).toBe('application/json');
		expect(mediaType({ 'Content-Type': 'text/html' })).toBe('text/html');
		expect(mediaType({ 'X-Other': '1' })).toBe('');
		expect(mediaType(undefined)).toBe('');
	});

	it('is part of the response result', () => {
		const r = responseResult({ ...data, headers: { 'Content-Type': 'text/plain; charset=x' } }, []);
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
});
