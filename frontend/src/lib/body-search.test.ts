import { describe, expect, it } from 'vitest';
import { findMatches, highlightSegments, matchSummary, MAX_MATCHES, stepMatch } from './body-search';

describe('findMatches', () => {
	it('finds every occurrence, case-insensitively by default', () => {
		const r = findMatches('Pika pika PIKA', 'pika');
		expect(r.starts).toEqual([0, 5, 10]);
		expect(r.length).toBe(4);
		expect(r.capped).toBe(false);
	});

	it('can be case-sensitive', () => {
		expect(findMatches('Pika pika PIKA', 'pika', true).starts).toEqual([5]);
	});

	it('treats the query literally, not as a regular expression', () => {
		expect(findMatches('a.b a+b axb', 'a.b').starts).toEqual([0]);
		expect(findMatches('1+1=2 (x)', '1+1').starts).toEqual([0]);
		expect(findMatches('(x)', '(x)').starts).toEqual([0]);
		expect(findMatches('a\\b', '\\').starts).toEqual([1]);
	});

	it('does not report overlapping matches', () => {
		expect(findMatches('aaaa', 'aa').starts).toEqual([0, 2]);
	});

	it('matches nothing for an empty query or text', () => {
		expect(findMatches('abc', '').starts).toEqual([]);
		expect(findMatches('', 'a').starts).toEqual([]);
	});

	it('finds text across lines and non-ASCII characters', () => {
		expect(findMatches('line1\nline2', 'e2').starts).toEqual([9]);
		expect(findMatches('héllo wörld', 'wörld').starts).toEqual([6]);
	});

	it('caps the number of matches', () => {
		const r = findMatches('a'.repeat(MAX_MATCHES + 50), 'a');
		expect(r.starts.length).toBe(MAX_MATCHES);
		expect(r.capped).toBe(true);
	});
});

describe('highlightSegments', () => {
	it('splits around matches and reassembles to the original text', () => {
		const text = 'xx pika yy pika';
		const r = findMatches(text, 'pika');
		const segs = highlightSegments(text, r);
		expect(segs.map((s) => s.text).join('')).toBe(text);
		expect(segs.filter((s) => s.match >= 0).map((s) => [s.text, s.match])).toEqual([
			['pika', 0],
			['pika', 1],
		]);
	});

	it('returns the whole text when nothing matches', () => {
		expect(highlightSegments('abc', findMatches('abc', 'z'))).toEqual([{ text: 'abc', match: -1 }]);
	});

	it('handles a match at the very start and end', () => {
		const r = findMatches('abab', 'ab');
		expect(highlightSegments('abab', r).map((s) => s.match)).toEqual([0, 1]);
	});
});

describe('stepMatch', () => {
	it('wraps in both directions', () => {
		expect(stepMatch(0, 1, 3)).toBe(1);
		expect(stepMatch(2, 1, 3)).toBe(0);
		expect(stepMatch(0, -1, 3)).toBe(2);
		expect(stepMatch(0, 1, 0)).toBe(0);
	});
});

describe('matchSummary', () => {
	it('reports the position, no matches, or a capped count', () => {
		expect(matchSummary(0, findMatches('a a', 'a'), 'a')).toBe('1 of 2');
		expect(matchSummary(0, findMatches('abc', 'z'), 'z')).toBe('No matches');
		expect(matchSummary(0, findMatches('abc', ''), '')).toBe('');
		expect(matchSummary(5, findMatches('a'.repeat(MAX_MATCHES + 1), 'a'), 'a')).toBe(`6 of ${MAX_MATCHES}+`);
	});
});
