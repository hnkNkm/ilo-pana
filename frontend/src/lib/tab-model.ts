// Pure rules for request tabs: titles and the tab to show after one closes.

export const MAX_TITLE_LENGTH = 32;

/** The part of a URL a tab title shows: the path (no query), or the host when there is none. */
function shortUrl(url: string): string {
	let rest = url.trim().replace(/^[a-z][a-z0-9+.-]*:\/\//i, '');
	// a leading {{BASE}} stands for scheme and host
	const variable = /^\{\{[^}]*\}\}/.exec(rest);
	const afterVariable = variable ? rest.slice(variable[0].length) : null;
	if (afterVariable !== null && afterVariable.startsWith('/')) rest = afterVariable;
	else if (afterVariable === null) {
		const slash = rest.indexOf('/');
		if (slash >= 0) rest = rest.slice(slash);
	}
	const query = rest.search(/[?#]/);
	return query >= 0 ? rest.slice(0, query) || rest : rest;
}

function truncate(text: string): string {
	return text.length > MAX_TITLE_LENGTH ? `${text.slice(0, MAX_TITLE_LENGTH - 1)}…` : text;
}

/** "get-pet" for a saved request, else "GET /pets/1"; "New request" while the URL is empty. */
export function tabTitle(savedName: string | undefined | null, method: string, url: string): string {
	const name = savedName?.trim();
	if (name) return truncate(name);
	if (url.trim() === '') return 'New request';
	return truncate(`${method} ${shortUrl(url)}`);
}

/**
 * The index to activate after closing the tab at `closedIndex` of `count`
 * tabs: the one that moves into its place (right neighbour), else the left
 * one. -1 when no tab is left.
 */
export function indexAfterClose(closedIndex: number, count: number): number {
	const remaining = count - 1;
	if (remaining <= 0) return -1;
	return Math.min(closedIndex, remaining - 1);
}

/** Index for "go to tab N" (1-based): 9 is always the last tab; others must exist. */
export function indexForShortcut(n: number, count: number): number | null {
	if (n === 9) return count > 0 ? count - 1 : null;
	return n >= 1 && n <= count ? n - 1 : null;
}

/** The index `delta` steps from `current`, wrapping around. */
export function cycleIndex(current: number, delta: number, count: number): number {
	if (count === 0) return 0;
	return (((current + delta) % count) + count) % count;
}
