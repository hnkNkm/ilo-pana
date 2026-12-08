// History suggestions for the URL field.

export const MAX_SUGGESTIONS = 8;

/**
 * URLs from `history` (most recent first) to suggest for what is typed:
 * case-insensitive substring matches, without the exact current value.
 * An empty query suggests the most recent ones.
 */
export function suggestUrls(history: ReadonlyArray<string>, query: string, limit = MAX_SUGGESTIONS): string[] {
	const q = query.trim().toLowerCase();
	const out: string[] = [];
	for (const url of history) {
		if (url === query || (q !== '' && !url.toLowerCase().includes(q))) continue;
		out.push(url);
		if (out.length >= limit) break;
	}
	return out;
}

/** Next highlighted index when moving through `count` suggestions (-1 = none), wrapping around. */
export function moveHighlight(current: number, delta: 1 | -1, count: number): number {
	if (count === 0) return -1;
	if (current < 0) return delta === 1 ? 0 : count - 1;
	return (current + delta + count) % count;
}
