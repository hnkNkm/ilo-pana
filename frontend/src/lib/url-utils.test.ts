import { describe, expect, it } from 'vitest';
import { buildUrlFromParams, mergeParamsFromUrl, parseQueryParams } from './url-utils';

describe('parseQueryParams', () => {
	it('returns [] for a URL without query string', () => {
		expect(parseQueryParams('https://example.com/path')).toEqual([]);
	});

	it('parses a single param', () => {
		expect(parseQueryParams('https://example.com/path?a=1')).toEqual([
			{ key: 'a', value: '1', enabled: true },
		]);
	});

	it('parses multiple params and decodes values', () => {
		expect(parseQueryParams('https://example.com/path?name=hello%20world&n=2')).toEqual([
			{ key: 'name', value: 'hello world', enabled: true },
			{ key: 'n', value: '2', enabled: true },
		]);
	});

	it('handles params without a value', () => {
		expect(parseQueryParams('https://example.com/path?flag&x=1')).toEqual([
			{ key: 'flag', value: '', enabled: true },
			{ key: 'x', value: '1', enabled: true },
		]);
	});

	it('keeps raw text when decoding fails', () => {
		expect(parseQueryParams('https://example.com/path?bad=%ZZ')).toEqual([
			{ key: 'bad', value: '%ZZ', enabled: true },
		]);
	});

	it('skips empty segments', () => {
		expect(parseQueryParams('https://example.com/path?a=1&&b=2')).toEqual([
			{ key: 'a', value: '1', enabled: true },
			{ key: 'b', value: '2', enabled: true },
		]);
	});
});

describe('buildUrlFromParams', () => {
	it('returns the base URL when there are no enabled params', () => {
		expect(buildUrlFromParams('https://example.com/path', [])).toBe('https://example.com/path');
		expect(buildUrlFromParams('https://example.com/path', [{ key: 'old', value: '1', enabled: false }])).toBe('https://example.com/path');
	});

	it('skips disabled and empty-key params', () => {
		const params = [
			{ key: 'a', value: '1', enabled: false },
			{ key: '', value: 'x', enabled: true },
			{ key: 'b', value: '2', enabled: true },
		];
		expect(buildUrlFromParams('https://example.com/path', params)).toBe('https://example.com/path?b=2');
	});

	it('encodes keys and values', () => {
		expect(buildUrlFromParams('https://example.com/path', [{ key: 'q', value: 'a b&c', enabled: true }])).toBe(
			'https://example.com/path?q=a%20b%26c'
		);
	});
});

describe('{{VAR}} tokens', () => {
	it('are kept verbatim in rebuilt query strings', () => {
		const url = buildUrlFromParams('https://example.com/p', [
			{ key: 'token', value: '{{TOKEN}}', enabled: true },
			{ key: 'q', value: 'a b {{ X }}&c', enabled: true },
		]);
		expect(url).toBe('https://example.com/p?token={{TOKEN}}&q=a%20b%20{{ X }}%26c');
	});

	it('still encode braces that are not a variable token', () => {
		expect(buildUrlFromParams('https://e.com', [{ key: 'q', value: '{a}', enabled: true }])).toBe('https://e.com?q=%7Ba%7D');
	});

	it('round-trip through parse and rebuild', () => {
		const url = 'https://e.com/p?token={{TOKEN}}&n=1';
		expect(buildUrlFromParams(url, parseQueryParams(url))).toBe(url);
	});
});

describe('URL structure', () => {
	it('keeps everything after the first "?" in the query', () => {
		expect(parseQueryParams('https://e.com/p?next=/a?b=1&x=2')).toEqual([
			{ key: 'next', value: '/a?b=1', enabled: true },
			{ key: 'x', value: '2', enabled: true },
		]);
	});

	it('decodes "+" as a space', () => {
		expect(parseQueryParams('https://e.com/p?q=a+b%2Bc')).toEqual([{ key: 'q', value: 'a b+c', enabled: true }]);
	});

	it('does not treat the fragment as part of the query', () => {
		expect(parseQueryParams('https://e.com/p?a=1#frag?x=2')).toEqual([{ key: 'a', value: '1', enabled: true }]);
		expect(parseQueryParams('https://e.com/p#frag?x=2')).toEqual([]);
	});

	it('preserves the fragment on rebuild', () => {
		const params = [{ key: 'a', value: '1', enabled: true }];
		expect(buildUrlFromParams('https://e.com/p#top', params)).toBe('https://e.com/p?a=1#top');
		expect(buildUrlFromParams('https://e.com/p?old=1#top', params)).toBe('https://e.com/p?a=1#top');
		expect(buildUrlFromParams('https://e.com/p?old=1#top', [])).toBe('https://e.com/p#top');
	});

	it('replaces a stale query when rebuilding from a full URL', () => {
		expect(buildUrlFromParams('https://e.com/p?old=1', [{ key: 'a', value: '2', enabled: true }])).toBe('https://e.com/p?a=2');
	});
});

describe('mergeParamsFromUrl', () => {
	it('keeps disabled rows when the URL is edited by hand', () => {
		const rows = [
			{ id: '1', key: 'a', value: '1', enabled: true },
			{ id: '2', key: 'off', value: 'x', enabled: false },
			{ id: '3', key: 'b', value: '2', enabled: true },
		];
		const merged = mergeParamsFromUrl('https://e.com/p?a=10&b=20', rows);
		expect(merged).toEqual([
			{ id: '1', key: 'a', value: '10', enabled: true },
			{ id: '2', key: 'off', value: 'x', enabled: false },
			{ id: '3', key: 'b', value: '20', enabled: true },
		]);
	});

	it('drops enabled rows removed from the URL and appends new ones', () => {
		const rows = [
			{ id: '1', key: 'a', value: '1', enabled: true },
			{ id: '2', key: 'b', value: '2', enabled: true },
		];
		expect(mergeParamsFromUrl('https://e.com/p?a=1', rows)).toEqual([{ id: '1', key: 'a', value: '1', enabled: true }]);
		expect(mergeParamsFromUrl('https://e.com/p?a=1&b=2&c=3', rows).map((r) => r.key)).toEqual(['a', 'b', 'c']);
	});

	it('leaves blank in-progress rows alone', () => {
		const rows = [
			{ id: '1', key: '', value: '', enabled: true },
			{ id: '2', key: 'a', value: '1', enabled: true },
		];
		expect(mergeParamsFromUrl('https://e.com/p?a=5', rows)).toEqual([
			{ id: '1', key: '', value: '', enabled: true },
			{ id: '2', key: 'a', value: '5', enabled: true },
		]);
	});
});
