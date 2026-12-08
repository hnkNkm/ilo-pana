import { describe, expect, it } from 'vitest';
import { flattenJson, visibleEntries, type TreeEntry } from './json-tree';
import { defaultExpanded, LARGE_TREE_ENTRIES, positionOf, scrollTopToReveal, treeKey, windowRange } from './tree-nav';

describe('windowRange', () => {
	it('renders the rows in view plus overscan and sizes the scroll area for all rows', () => {
		const w = windowRange(1000, 20, 400, 200, 3);
		// rows 20..30 are visible; 3 extra on both sides
		expect(w).toEqual({ start: 17, end: 33, offsetTop: 340, totalHeight: 20000 });
	});

	it('clamps at the start and end of the list', () => {
		expect(windowRange(100, 20, 0, 100, 4)).toMatchObject({ start: 0, end: 9, offsetTop: 0 });
		const end = windowRange(100, 20, 100 * 20 - 100, 100, 4);
		expect(end.end).toBe(100);
		expect(end.start).toBe(100 - 5 - 4);
	});

	it('renders a bounded number of rows for a huge list', () => {
		const w = windowRange(400_000, 22, 22 * 123_456, 600);
		expect(w.end - w.start).toBeLessThan(60);
		expect(w.totalHeight).toBe(400_000 * 22);
		expect(w.start).toBeLessThanOrEqual(123_456);
		expect(w.end).toBeGreaterThan(123_456 + 26);
	});

	it('handles an empty list, a tiny list and a stale scroll position', () => {
		expect(windowRange(0, 20, 500, 200)).toEqual({ start: 0, end: 0, offsetTop: 0, totalHeight: 0 });
		expect(windowRange(3, 20, 0, 500)).toMatchObject({ start: 0, end: 3 });
		// scrollTop beyond the end (the list just shrank): still renders the last row
		const stale = windowRange(5, 20, 10_000, 200, 2);
		expect(stale.end).toBe(5);
		expect(stale.end - stale.start).toBeGreaterThanOrEqual(1);
		expect(windowRange(10, 20, -50, 100, 0).start).toBe(0);
	});
});

describe('scrollTopToReveal', () => {
	it('moves the least that makes the row visible', () => {
		expect(scrollTopToReveal(10, 20, 0, 100)).toBe(120); // below: align the row to the bottom
		expect(scrollTopToReveal(2, 20, 100, 100)).toBe(40); // above: align to the top
		expect(scrollTopToReveal(7, 20, 100, 100)).toBe(100); // already visible
		expect(scrollTopToReveal(0, 20, 0, 100)).toBe(0);
	});
});

describe('defaultExpanded', () => {
	it('opens everything in a small tree', () => {
		expect(defaultExpanded({ depth: 7 }, LARGE_TREE_ENTRIES)).toBe(true);
	});

	it('keeps only the first levels open in a large tree', () => {
		expect(defaultExpanded({ depth: 0 }, LARGE_TREE_ENTRIES + 1)).toBe(true);
		expect(defaultExpanded({ depth: 1 }, LARGE_TREE_ENTRIES + 1)).toBe(true);
		expect(defaultExpanded({ depth: 2 }, LARGE_TREE_ENTRIES + 1)).toBe(false);
	});
});

// {a: {b: 1, c: [10, 20]}, d: 2, e: {}}
const entries = flattenJson({ a: { b: 1, c: [10, 20] }, d: 2, e: {} });
const byPath = (p: string) => entries.find((e) => e.path.join('/') === p)!;

function visibleWith(collapsed: string[] = []) {
	const isExpanded = (e: TreeEntry) => !collapsed.includes(e.path.join('/'));
	return { visible: visibleEntries(entries, isExpanded), isExpanded };
}

describe('positionOf', () => {
	it('finds an entry by index in the visible list, or -1 when hidden', () => {
		const { visible } = visibleWith(['a']);
		expect(positionOf(visible, byPath('d').index)).toBe(visible.findIndex((e) => e.path.join('/') === 'd'));
		expect(positionOf(visible, byPath('a/b').index)).toBe(-1);
		expect(positionOf([], 0)).toBe(-1);
	});
});

describe('treeKey', () => {
	const pathAt = (visible: readonly TreeEntry[], pos: number) => visible[pos].path.join('/');

	it('Arrow Down/Up/Home/End move focus within bounds', () => {
		const { visible, isExpanded } = visibleWith();
		expect(treeKey('ArrowDown', visible, 0, isExpanded)).toEqual({ kind: 'focus', pos: 1 });
		expect(treeKey('ArrowUp', visible, 0, isExpanded)).toEqual({ kind: 'none' });
		expect(treeKey('ArrowDown', visible, visible.length - 1, isExpanded)).toEqual({ kind: 'none' });
		expect(treeKey('Home', visible, 3, isExpanded)).toEqual({ kind: 'focus', pos: 0 });
		expect(treeKey('End', visible, 3, isExpanded)).toEqual({ kind: 'focus', pos: visible.length - 1 });
		expect(treeKey('Home', visible, 0, isExpanded)).toEqual({ kind: 'none' });
	});

	it('Arrow Right expands a collapsed container, then enters it; leaves and empty containers do nothing', () => {
		const { visible, isExpanded } = visibleWith(['a']);
		expect(treeKey('ArrowRight', visible, 0, isExpanded)).toEqual({ kind: 'expand', pos: 0 });
		const open = visibleWith();
		expect(treeKey('ArrowRight', open.visible, 0, open.isExpanded)).toEqual({ kind: 'focus', pos: 1 });
		const leafPos = open.visible.findIndex((e) => e.path.join('/') === 'a/b');
		expect(treeKey('ArrowRight', open.visible, leafPos, open.isExpanded)).toEqual({ kind: 'none' });
		const emptyPos = open.visible.findIndex((e) => e.path.join('/') === 'e');
		expect(treeKey('ArrowRight', open.visible, emptyPos, open.isExpanded)).toEqual({ kind: 'none' });
	});

	it('Arrow Left collapses an open container, otherwise goes to the parent', () => {
		const { visible, isExpanded } = visibleWith();
		const cPos = visible.findIndex((e) => e.path.join('/') === 'a/c');
		expect(treeKey('ArrowLeft', visible, cPos, isExpanded)).toEqual({ kind: 'collapse', pos: cPos });
		const leaf = visible.findIndex((e) => e.path.join('/') === 'a/c/1');
		const to = treeKey('ArrowLeft', visible, leaf, isExpanded);
		expect(to.kind === 'focus' && pathAt(visible, to.pos)).toBe('a/c');
		// a collapsed container goes to its parent; a top-level one has none
		const collapsed = visibleWith(['a/c']);
		const cp = collapsed.visible.findIndex((e) => e.path.join('/') === 'a/c');
		const up = treeKey('ArrowLeft', collapsed.visible, cp, collapsed.isExpanded);
		expect(up.kind === 'focus' && pathAt(collapsed.visible, up.pos)).toBe('a');
		const dPos = visible.findIndex((e) => e.path.join('/') === 'd');
		expect(treeKey('ArrowLeft', visible, dPos, isExpanded)).toEqual({ kind: 'none' });
	});

	it('Enter and Space toggle containers only', () => {
		const { visible, isExpanded } = visibleWith(['a/c']);
		expect(treeKey('Enter', visible, 0, isExpanded)).toEqual({ kind: 'collapse', pos: 0 });
		const cp = visible.findIndex((e) => e.path.join('/') === 'a/c');
		expect(treeKey(' ', visible, cp, isExpanded)).toEqual({ kind: 'expand', pos: cp });
		const leaf = visible.findIndex((e) => e.path.join('/') === 'd');
		expect(treeKey('Enter', visible, leaf, isExpanded)).toEqual({ kind: 'none' });
	});

	it('ignores other keys and out-of-range positions', () => {
		const { visible, isExpanded } = visibleWith();
		expect(treeKey('a', visible, 0, isExpanded)).toEqual({ kind: 'none' });
		expect(treeKey('ArrowDown', visible, -1, isExpanded)).toEqual({ kind: 'none' });
		expect(treeKey('ArrowDown', [], 0, isExpanded)).toEqual({ kind: 'none' });
	});

	it('finds the parent of a row among many siblings quickly', () => {
		const big = flattenJson({ list: Array.from({ length: 200_000 }, (_, i) => i) });
		const visible = visibleEntries(big, () => true);
		const res = treeKey('ArrowLeft', visible, 150_000, () => true);
		expect(res).toEqual({ kind: 'focus', pos: 0 });
	});
});

describe('sibling position', () => {
	it('records each entry\'s position among its siblings for aria-posinset/setsize', () => {
		const e = flattenJson({ a: [1, 2, 3], b: 0 });
		const get = (p: string) => e.find((x) => x.path.join('/') === p)!;
		expect([get('a').setPos, get('a').setSize]).toEqual([1, 2]);
		expect([get('b').setPos, get('b').setSize]).toEqual([2, 2]);
		expect([get('a/2').setPos, get('a/2').setSize]).toEqual([3, 3]);
	});
});
