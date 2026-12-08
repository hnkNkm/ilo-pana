import { describe, expect, it } from 'vitest';
import { findMatches } from './body-search';
import { buildRows, rowOfOffset, rowSegments } from './text-rows';

const rowTexts = (text: string, cols?: number) => {
	const r = buildRows(text, cols);
	return r.starts.map((s, i) => text.slice(s, r.ends[i]));
};

describe('buildRows', () => {
	it('makes one row per line, keeping empty lines, without a row after a final newline', () => {
		expect(rowTexts('a\nb\n\nc')).toEqual(['a', 'b', '', 'c']);
		expect(rowTexts('a\nb\n')).toEqual(['a', 'b']);
		expect(rowTexts('\n')).toEqual(['']);
		expect(rowTexts('')).toEqual(['']);
	});

	it('drops the carriage return of CRLF lines', () => {
		expect(rowTexts('a\r\nb\r\n')).toEqual(['a', 'b']);
	});

	it('wraps long lines at the column limit and loses no characters', () => {
		const line = 'x'.repeat(25);
		const rows = rowTexts(`${line}\nshort`, 10);
		expect(rows).toEqual(['x'.repeat(10), 'x'.repeat(10), 'x'.repeat(5), 'short']);
	});

	it('handles one huge line (minified JSON) as many bounded rows', () => {
		const text = '{"a":' + '1,'.repeat(500_000) + '2}';
		const rows = buildRows(text, 200);
		expect(rows.starts.length).toBe(Math.ceil(text.length / 200));
		expect(Math.max(...rows.starts.map((s, i) => rows.ends[i] - s))).toBe(200);
	});
});

describe('rowOfOffset', () => {
	it('maps text offsets to rows; a newline belongs to the row it ends', () => {
		const text = 'ab\ncd\nef';
		const rows = buildRows(text);
		expect(rowOfOffset(rows, 0)).toBe(0);
		expect(rowOfOffset(rows, 2)).toBe(0); // the \n
		expect(rowOfOffset(rows, 3)).toBe(1);
		expect(rowOfOffset(rows, 7)).toBe(2);
	});
});

describe('rowSegments', () => {
	it('marks the matches inside a row and numbers them globally', () => {
		const text = 'foo bar\nbar foo bar';
		const rows = buildRows(text);
		const result = findMatches(text, 'bar');
		expect(rowSegments(text, rows, 0, result)).toEqual([
			{ text: 'foo ', match: -1 },
			{ text: 'bar', match: 0 },
		]);
		expect(rowSegments(text, rows, 1, result)).toEqual([
			{ text: 'bar', match: 1 },
			{ text: ' foo ', match: -1 },
			{ text: 'bar', match: 2 },
		]);
	});

	it('clips a match that spans a wrap point to both rows', () => {
		const text = 'abcdefghij';
		const rows = buildRows(text, 5);
		const result = findMatches(text, 'efgh');
		expect(rowSegments(text, rows, 0, result)).toEqual([
			{ text: 'abcd', match: -1 },
			{ text: 'e', match: 0 },
		]);
		expect(rowSegments(text, rows, 1, result)).toEqual([
			{ text: 'fgh', match: 0 },
			{ text: 'ij', match: -1 },
		]);
	});

	it('returns the plain row when nothing matches, and an empty segment for an empty row', () => {
		const text = 'a\n\nb';
		const rows = buildRows(text);
		const none = findMatches(text, 'z');
		expect(rowSegments(text, rows, 0, none)).toEqual([{ text: 'a', match: -1 }]);
		expect(rowSegments(text, rows, 1, findMatches(text, 'a'))).toEqual([{ text: '', match: -1 }]);
	});

	it('reassembles every row of a large text exactly, with many matches', () => {
		const text = Array.from({ length: 5000 }, (_, i) => `line ${i} needle ${i % 7}`).join('\n');
		const rows = buildRows(text, 12);
		const result = findMatches(text, 'needle');
		const rebuilt = rows.starts.map((_, i) => rowSegments(text, rows, i, result).map((s) => s.text).join(''));
		expect(rebuilt.join('')).toBe(text.replace(/\n/g, ''));
		const marked = new Set(rows.starts.flatMap((_, i) => rowSegments(text, rows, i, result).filter((s) => s.match >= 0).map((s) => s.match)));
		expect(marked.size).toBe(result.starts.length);
	});
});
