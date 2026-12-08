import { describe, expect, it } from 'vitest';
import { cookieFlags, cookieLifetime, formatMs, formatSeconds, redirectChain, requestBodySummary, timingSegments } from './response-details';
import type { CookieInfo } from './response-state';
import { formatBytes } from './format';

const timing = { dnsMs: 5, connectMs: 10, tlsMs: 20, firstByteMs: 100, downloadMs: 50, totalMs: 150 };

describe('timingSegments', () => {
	it('derives the server wait from the first byte time and lays phases end to end', () => {
		const segs = timingSegments(timing);
		expect(segs.map((s) => [s.phase, s.ms])).toEqual([
			['dns', 5],
			['connect', 10],
			['tls', 20],
			['wait', 65],
			['download', 50],
		]);
		expect(segs[0].offsetPct).toBe(0);
		expect(segs[3].offsetPct).toBeCloseTo((35 / 150) * 100);
		const last = segs[4];
		expect(last.offsetPct + last.widthPct).toBeCloseTo(100);
	});

	it('keeps zero phases as empty segments and never goes negative', () => {
		const segs = timingSegments({ dnsMs: 0, connectMs: 0, tlsMs: 0, firstByteMs: 8, downloadMs: 0, totalMs: 8 });
		expect(segs.find((s) => s.phase === 'tls')).toMatchObject({ ms: 0, widthPct: 0 });
		expect(segs.find((s) => s.phase === 'wait')?.widthPct).toBe(100);
		const odd = timingSegments({ dnsMs: 5, connectMs: 5, tlsMs: 5, firstByteMs: 2, downloadMs: 0, totalMs: 20 });
		expect(odd.find((s) => s.phase === 'wait')?.ms).toBe(0);
	});

	it('handles an all-zero timing without dividing by zero', () => {
		const segs = timingSegments({ dnsMs: 0, connectMs: 0, tlsMs: 0, firstByteMs: 0, downloadMs: 0, totalMs: 0 });
		expect(segs.every((s) => s.widthPct === 0 && s.offsetPct === 0)).toBe(true);
	});
});

describe('formatSeconds', () => {
	it('picks a readable unit', () => {
		expect(formatSeconds(45)).toBe('45 s');
		expect(formatSeconds(300)).toBe('5 min');
		expect(formatSeconds(5400)).toBe('1.5 h');
		expect(formatSeconds(86400 * 30)).toBe('30 d');
	});
});

describe('formatMs', () => {
	it('scales the unit and precision', () => {
		expect(formatMs(0.44)).toBe('0.4 ms');
		expect(formatMs(12.4)).toBe('12 ms');
		expect(formatMs(1234)).toBe('1.23 s');
	});
});

const cookie: CookieInfo = { name: 'a', value: 'b', domain: '', path: '/', expires: '', maxAge: 0, secure: false, httpOnly: false, sameSite: '', raw: '' };

describe('cookie helpers', () => {
	it('describes the lifetime', () => {
		expect(cookieLifetime(cookie)).toBe('Session');
		expect(cookieLifetime({ ...cookie, expires: '2026-10-21T07:28:00Z' })).toBe('2026-10-21 07:28 UTC');
		expect(cookieLifetime({ ...cookie, maxAge: 3600, expires: '2026-10-21T07:28:00Z' })).toBe('1 h (Max-Age)');
		expect(cookieLifetime({ ...cookie, maxAge: -1 })).toBe('deleted');
	});

	it('lists flags in a fixed order', () => {
		expect(cookieFlags(cookie)).toEqual([]);
		expect(cookieFlags({ ...cookie, secure: true, httpOnly: true, sameSite: 'Lax' })).toEqual(['Secure', 'HttpOnly', 'SameSite=Lax']);
	});
});

describe('redirectChain', () => {
	it('ends with the final response; a direct response is a chain of one', () => {
		expect(redirectChain([], '200 OK', 'https://e.com/')).toEqual([{ status: '200 OK', method: '', url: 'https://e.com/' }]);
		const chain = redirectChain([{ method: 'POST', url: 'https://e.com/a', statusCode: 303 }], '200 OK', 'https://e.com/b');
		expect(chain.map((s) => s.status)).toEqual(['303', '200 OK']);
		expect(chain[0].method).toBe('POST');
	});
});

describe('requestBodySummary', () => {
	const base = { method: 'POST', url: 'u', headers: [], bodySize: 3, body: 'abc', bodyIsBinary: false };
	it('summarises the sent body', () => {
		expect(requestBodySummary({ ...base, bodySize: 0, body: '' }, formatBytes)).toBe('No body');
		expect(requestBodySummary(base, formatBytes)).toBe('3 B');
		expect(requestBodySummary({ ...base, bodySize: 5000, body: 'abc' }, formatBytes)).toContain('showing the start');
		expect(requestBodySummary({ ...base, bodySize: 2048, body: '', bodyIsBinary: true }, formatBytes)).toBe('Binary body, 2 KB');
		expect(requestBodySummary({ ...base, bodySize: -1 }, formatBytes)).toBe('unknown size');
	});
});
