// Splits a large text into display rows (one per line, long lines wrapped at a
// fixed column) without copying it, so a windowed view can render just the
// rows in view. Pure; shared by the response viewer's large-body mode.

import type { SearchResult, Segment } from './body-search';

/** Bodies longer than this are shown in the windowed view instead of one <pre>. */
export const LARGE_TEXT_LIMIT = 256_000;
/** Longer lines wrap into several rows of this many characters. */
export const ROW_COLUMNS = 200;

export interface TextRows {
	/** Row i is text.slice(starts[i], ends[i]). */
	starts: number[];
	ends: number[];
}

export function buildRows(text: string, columns = ROW_COLUMNS): TextRows {
	const starts: number[] = [];
	const ends: number[] = [];
	const len = text.length;
	let pos = 0;
	while (pos <= len) {
		if (pos === len && len > 0 && text.charCodeAt(len - 1) === 10) break; // no empty row after a final newline
		const nl = text.indexOf('\n', pos);
		const lineEnd = nl < 0 ? len : nl;
		// \r\n: the \r is not part of the row
		const contentEnd = lineEnd > pos && text.charCodeAt(lineEnd - 1) === 13 ? lineEnd - 1 : lineEnd;
		let chunk = pos;
		do {
			const end = Math.min(contentEnd, chunk + columns);
			starts.push(chunk);
			ends.push(end);
			chunk = end;
		} while (chunk < contentEnd);
		pos = lineEnd + 1;
	}
	return { starts, ends };
}

/** The row containing text offset `offset` (an offset in a line break belongs to the row before it). */
export function rowOfOffset(rows: TextRows, offset: number): number {
	let lo = 0;
	let hi = rows.starts.length - 1;
	let found = 0;
	while (lo <= hi) {
		const mid = (lo + hi) >> 1;
		if (rows.starts[mid] <= offset) {
			found = mid;
			lo = mid + 1;
		} else hi = mid - 1;
	}
	return found;
}

/** The row's text as segments, with the parts covered by search matches marked. */
export function rowSegments(text: string, rows: TextRows, row: number, result: SearchResult): Segment[] {
	const s = rows.starts[row];
	const e = rows.ends[row];
	const { starts: matches, length } = result;
	if (matches.length === 0 || length === 0) return [{ text: text.slice(s, e), match: -1 }];

	// first match that ends after the row starts
	let lo = 0;
	let hi = matches.length;
	while (lo < hi) {
		const mid = (lo + hi) >> 1;
		if (matches[mid] + length > s) hi = mid;
		else lo = mid + 1;
	}
	const segments: Segment[] = [];
	let pos = s;
	for (let m = lo; m < matches.length && matches[m] < e; m++) {
		const from = Math.max(matches[m], s);
		const to = Math.min(matches[m] + length, e);
		if (from > pos) segments.push({ text: text.slice(pos, from), match: -1 });
		segments.push({ text: text.slice(from, to), match: m });
		pos = to;
	}
	if (pos < e) segments.push({ text: text.slice(pos, e), match: -1 });
	if (segments.length === 0) segments.push({ text: '', match: -1 });
	return segments;
}
