// Find-in-body: pure matching and highlighting logic for the response viewer.

/** More matches than this are counted as "N+" and not highlighted, so a one-letter query on a 10 MB body stays cheap. */
export const MAX_MATCHES = 2000;

export interface SearchResult {
	/** Start offsets (UTF-16) of the matches, in order. */
	starts: number[];
	/** Length of each match (the query's length: matching is literal). */
	length: number;
	/** True when there are more matches than MAX_MATCHES. */
	capped: boolean;
}

const NONE: SearchResult = { starts: [], length: 0, capped: false };

function escapeRegExp(s: string): string {
	return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/** Literal (not regex) search of `query` in `text`. An empty query matches nothing. */
export function findMatches(text: string, query: string, caseSensitive = false): SearchResult {
	if (query === '' || text === '') return NONE;
	const re = new RegExp(escapeRegExp(query), caseSensitive ? 'g' : 'gi');
	const starts: number[] = [];
	let capped = false;
	for (const m of text.matchAll(re)) {
		if (starts.length === MAX_MATCHES) {
			capped = true;
			break;
		}
		starts.push(m.index);
	}
	return { starts, length: query.length, capped };
}

export interface Segment {
	text: string;
	/** Index of the match this segment is, or -1 for plain text between matches. */
	match: number;
}

/** Splits text at the matches so the view can wrap them in <mark>. */
export function highlightSegments(text: string, result: SearchResult): Segment[] {
	if (result.starts.length === 0) return [{ text, match: -1 }];
	const segments: Segment[] = [];
	let pos = 0;
	result.starts.forEach((start, i) => {
		if (start > pos) segments.push({ text: text.slice(pos, start), match: -1 });
		segments.push({ text: text.slice(start, start + result.length), match: i });
		pos = start + result.length;
	});
	if (pos < text.length) segments.push({ text: text.slice(pos), match: -1 });
	return segments;
}

/** The match index after stepping `delta` from `current`, wrapping around. */
export function stepMatch(current: number, delta: number, count: number): number {
	if (count === 0) return 0;
	return (((current + delta) % count) + count) % count;
}

/** "3 of 12", "No matches", "3 of 2000+". */
export function matchSummary(current: number, result: SearchResult, query: string): string {
	if (query === '') return '';
	if (result.starts.length === 0) return 'No matches';
	return `${current + 1} of ${result.starts.length}${result.capped ? '+' : ''}`;
}
