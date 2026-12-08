import { describe, expect, it } from 'vitest';
import { applyError, displayBody, EMPTY_BODY_PLACEHOLDER, NO_RESULT, responseResult } from './response-state';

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

describe('displayBody', () => {
	it('shows a placeholder only for an empty body', () => {
		expect(displayBody('')).toBe(EMPTY_BODY_PLACEHOLDER);
		expect(displayBody('{}')).toBe('{}');
		expect(displayBody(EMPTY_BODY_PLACEHOLDER)).toBe(EMPTY_BODY_PLACEHOLDER);
	});
});
