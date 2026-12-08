import { describe, expect, it } from 'vitest';
import { draftHasBody, bodyWarning, buildRequestHeaders, clampMaxRedirects, clampTimeoutSec, requestPayload, sendBlockedReason, type PayloadFormField } from './request-rules';

describe('clampMaxRedirects', () => {
	it('keeps whole numbers in 1..50 and replaces unusable input with the default', () => {
		expect(clampMaxRedirects(5)).toBe(5);
		expect(clampMaxRedirects(0)).toBe(1);
		expect(clampMaxRedirects(-3)).toBe(1);
		expect(clampMaxRedirects(500)).toBe(50);
		expect(clampMaxRedirects(2.6)).toBe(3);
		expect(clampMaxRedirects(null)).toBe(10);
		expect(clampMaxRedirects(NaN)).toBe(10);
	});
});

describe('clampTimeoutSec', () => {
	it('passes valid values through', () => {
		expect(clampTimeoutSec(45)).toBe(45);
		expect(clampTimeoutSec(1)).toBe(1);
		expect(clampTimeoutSec(300)).toBe(300);
	});

	it('clamps out-of-range values', () => {
		expect(clampTimeoutSec(0)).toBe(1);
		expect(clampTimeoutSec(-5)).toBe(1);
		expect(clampTimeoutSec(0.2)).toBe(1);
		expect(clampTimeoutSec(9999)).toBe(300);
	});

	it('falls back to the default for empty or non-numeric input', () => {
		expect(clampTimeoutSec(null)).toBe(30);
		expect(clampTimeoutSec(undefined)).toBe(30);
		expect(clampTimeoutSec(NaN)).toBe(30);
		expect(clampTimeoutSec(Infinity)).toBe(30);
	});
});

const field = (over: Partial<PayloadFormField> = {}): PayloadFormField => ({ key: 'avatar', type: 'file', fileReady: false, ...over });

describe('requestPayload', () => {
	it('never sends a body for HEAD', () => {
		const p = { body: '{"a":1}', bodyFormat: 'form-data' as const, formFields: [field()] };
		expect(requestPayload('HEAD', p)).toEqual({ body: '', bodyFormat: 'raw', formFields: [] });
	});

	it('keeps the body for GET and other methods', () => {
		const p = { body: '{"a":1}', bodyFormat: 'raw' as const, formFields: [] };
		expect(requestPayload('GET', p)).toBe(p);
		expect(requestPayload('POST', p)).toBe(p);
	});
});

describe('bodyWarning', () => {
	const raw = (body: string) => ({ body, bodyFormat: 'raw' as const, formFields: [] });

	it('warns about a GET with a body and HEAD that will drop it', () => {
		expect(bodyWarning('GET', raw('{}'))).toMatch(/GET with body/);
		expect(bodyWarning('HEAD', raw('{}'))).toMatch(/HEAD/);
	});

	it('is silent without body content or for body-carrying methods', () => {
		expect(bodyWarning('GET', raw('  '))).toBe('');
		expect(bodyWarning('POST', raw('{}'))).toBe('');
	});

	it('counts named form fields as body content', () => {
		expect(bodyWarning('GET', { body: '', bodyFormat: 'urlencoded', formFields: [{ key: 'a' }] })).toMatch(/GET with body/);
		expect(bodyWarning('GET', { body: '', bodyFormat: 'urlencoded', formFields: [{ key: ' ' }] })).toBe('');
	});
});

describe('sendBlockedReason', () => {
	const form = (formFields: PayloadFormField[]) => ({ body: '', bodyFormat: 'form-data' as const, formFields });

	it('blocks when a file field has no chosen file', () => {
		expect(sendBlockedReason('POST', form([field()]))).toMatch(/"avatar"/);
	});

	it('allows once the file is attached, for text fields, and unnamed rows', () => {
		expect(sendBlockedReason('POST', form([field({ fileReady: true })]))).toBe('');
		expect(sendBlockedReason('POST', form([field({ type: 'text' })]))).toBe('');
		expect(sendBlockedReason('POST', form([field({ key: ' ' })]))).toBe('');
	});

	it('ignores file fields when the body is not multipart or the method is HEAD', () => {
		expect(sendBlockedReason('POST', { body: '', bodyFormat: 'urlencoded', formFields: [field()] })).toBe('');
		expect(sendBlockedReason('HEAD', form([field()]))).toBe('');
	});
});

describe('buildRequestHeaders', () => {
	const none = { type: 'none' as const, username: '', password: '', token: '' };

	it('keeps trimmed, named rows and skips blank names', () => {
		expect(buildRequestHeaders([{ key: ' Accept ', value: 'a' }, { key: ' ', value: 'x' }], none)).toEqual({ Accept: 'a' });
	});

	it('basic auth overrides a manual Authorization header of any case', () => {
		const rows = [{ key: 'authorization', value: 'manual' }, { key: 'X-Other', value: '1' }];
		const h = buildRequestHeaders(rows, { ...none, type: 'basic', username: 'al', password: 'pw' });
		expect(h).toEqual({ 'X-Other': '1', Authorization: `Basic ${btoa('al:pw')}` });
	});

	it('bearer auth overrides, UTF-8 basic credentials are encoded', () => {
		expect(buildRequestHeaders([{ key: 'Authorization', value: 'manual' }], { ...none, type: 'bearer', token: 'tok' })).toEqual({
			Authorization: 'Bearer tok',
		});
		const h = buildRequestHeaders([], { ...none, type: 'basic', username: 'é', password: '日' });
		expect(h.Authorization).toBe('Basic w6k65pel');
	});

	it('leaves a manual Authorization header when auth is none or incomplete', () => {
		const rows = [{ key: 'Authorization', value: 'manual' }];
		expect(buildRequestHeaders(rows, none)).toEqual({ Authorization: 'manual' });
		expect(buildRequestHeaders(rows, { ...none, type: 'bearer', token: '  ' })).toEqual({ Authorization: 'manual' });
		expect(buildRequestHeaders(rows, { ...none, type: 'basic', username: ' ', password: 'x' })).toEqual({ Authorization: 'manual' });
	});
});

describe('draftHasBody', () => {
	it('is true for a raw body or named form fields only', () => {
		expect(draftHasBody({ body: '{}', bodyFormat: 'raw', formFields: [] })).toBe(true);
		expect(draftHasBody({ body: ' ', bodyFormat: 'raw', formFields: [{ key: 'a' }] })).toBe(false);
		expect(draftHasBody({ body: '', bodyFormat: 'form-data', formFields: [{ key: 'a' }] })).toBe(true);
		expect(draftHasBody({ body: 'ignored', bodyFormat: 'urlencoded', formFields: [{ key: ' ' }] })).toBe(false);
	});
});

describe('buildRequestHeaders with disabled rows', () => {
	it('skips rows that are switched off', () => {
		const rows = [
			{ key: 'A', value: '1', enabled: true },
			{ key: 'B', value: '2', enabled: false },
			{ key: 'C', value: '3' },
		];
		expect(buildRequestHeaders(rows, { type: 'none', username: '', password: '', token: '' })).toEqual({ A: '1', C: '3' });
	});
});

describe('buildRequestHeaders with repeated names', () => {
	const none = { type: 'none' as const, username: '', password: '', token: '' };
	it('the last row wins, whatever the casing', () => {
		expect(
			buildRequestHeaders(
				[
					{ key: 'Accept', value: 'a' },
					{ key: 'accept', value: 'b' },
					{ key: 'X-A', value: '1' },
					{ key: 'X-A', value: '2' },
				],
				none
			)
		).toEqual({ accept: 'b', 'X-A': '2' });
	});

	it('a disabled later row does not replace an enabled one', () => {
		expect(buildRequestHeaders([{ key: 'A', value: '1' }, { key: 'a', value: '2', enabled: false }], none)).toEqual({ A: '1' });
	});
});
