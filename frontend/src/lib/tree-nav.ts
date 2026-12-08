// Pure logic for the JSON tree's keyboard navigation, windowing and default
// collapse state. No DOM or Svelte dependencies.

import type { TreeEntry } from './json-tree';

// ---- Windowing ---------------------------------------------------------------

export interface WindowRange {
	/** First and one-past-last row to render (indices into the visible list). */
	start: number;
	end: number;
	/** Pixel offset of the first rendered row, and the height of the whole list. */
	offsetTop: number;
	totalHeight: number;
}

/**
 * Which rows of a fixed-row-height list to render for a scroll position:
 * those intersecting the viewport plus `overscan` rows on each side.
 */
export function windowRange(
	total: number,
	rowHeight: number,
	scrollTop: number,
	viewportHeight: number,
	overscan = 8
): WindowRange {
	const totalHeight = total * rowHeight;
	if (total === 0 || rowHeight <= 0) return { start: 0, end: 0, offsetTop: 0, totalHeight: 0 };
	const first = Math.floor(Math.max(0, scrollTop) / rowHeight);
	const last = Math.ceil((Math.max(0, scrollTop) + Math.max(0, viewportHeight)) / rowHeight);
	const start = Math.min(total - 1, Math.max(0, first - overscan));
	const end = Math.min(total, Math.max(start + 1, last + overscan));
	return { start, end, offsetTop: start * rowHeight, totalHeight };
}

/** The scroll position that brings row `index` fully into view with the least movement. */
export function scrollTopToReveal(index: number, rowHeight: number, scrollTop: number, viewportHeight: number): number {
	const top = index * rowHeight;
	const bottom = top + rowHeight;
	if (top < scrollTop) return top;
	if (bottom > scrollTop + viewportHeight) return Math.max(0, bottom - viewportHeight);
	return scrollTop;
}

// ---- Default collapse state --------------------------------------------------

/** Trees with more entries than this start with deep containers collapsed. */
export const LARGE_TREE_ENTRIES = 5000;
/** In a large tree, containers at this depth or deeper start collapsed. */
export const LARGE_TREE_OPEN_DEPTH = 2;

/**
 * Whether a container is expanded before the user touches it. Small trees
 * open fully; large ones show the first levels only (entries at depth 0 and 1
 * are expanded, so their children are visible).
 */
export function defaultExpanded(entry: Pick<TreeEntry, 'depth'>, totalEntries: number): boolean {
	return totalEntries <= LARGE_TREE_ENTRIES || entry.depth < LARGE_TREE_OPEN_DEPTH;
}

// ---- Keyboard navigation -----------------------------------------------------

/** Position of the entry with this index in the visible list (sorted by index), or -1. */
export function positionOf(visible: readonly TreeEntry[], entryIndex: number): number {
	let lo = 0;
	let hi = visible.length - 1;
	while (lo <= hi) {
		const mid = (lo + hi) >> 1;
		const v = visible[mid].index;
		if (v === entryIndex) return mid;
		if (v < entryIndex) lo = mid + 1;
		else hi = mid - 1;
	}
	return -1;
}

export type TreeKeyResult =
	| { kind: 'focus'; pos: number }
	| { kind: 'expand'; pos: number }
	| { kind: 'collapse'; pos: number }
	| { kind: 'none' };

const NONE: TreeKeyResult = { kind: 'none' };

/**
 * What a key does in a tree (WAI-ARIA tree pattern) with the item at `pos` of
 * the visible list focused. The caller applies the result.
 */
export function treeKey(
	key: string,
	visible: readonly TreeEntry[],
	pos: number,
	isExpanded: (entry: TreeEntry) => boolean
): TreeKeyResult {
	if (pos < 0 || pos >= visible.length) return NONE;
	const entry = visible[pos];
	const last = visible.length - 1;
	switch (key) {
		case 'ArrowDown':
			return pos < last ? { kind: 'focus', pos: pos + 1 } : NONE;
		case 'ArrowUp':
			return pos > 0 ? { kind: 'focus', pos: pos - 1 } : NONE;
		case 'Home':
			return pos > 0 ? { kind: 'focus', pos: 0 } : NONE;
		case 'End':
			return pos < last ? { kind: 'focus', pos: last } : NONE;
		case 'ArrowRight':
			if (entry.isLeaf) return NONE;
			if (!isExpanded(entry)) return { kind: 'expand', pos };
			// an expanded container's first child directly follows it; an empty one has none
			return pos < last && visible[pos + 1].parent === entry.index ? { kind: 'focus', pos: pos + 1 } : NONE;
		case 'ArrowLeft': {
			if (!entry.isLeaf && isExpanded(entry)) return { kind: 'collapse', pos };
			if (entry.parent < 0) return NONE;
			const parentPos = positionOf(visible, entry.parent);
			return parentPos >= 0 ? { kind: 'focus', pos: parentPos } : NONE;
		}
		case 'Enter':
		case ' ':
			if (entry.isLeaf) return NONE;
			return { kind: isExpanded(entry) ? 'collapse' : 'expand', pos };
		default:
			return NONE;
	}
}
