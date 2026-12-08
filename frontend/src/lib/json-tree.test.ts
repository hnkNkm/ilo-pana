import { describe, expect, it } from 'vitest';
import { flattenJson, formatValue, searchEntries, visibleEntries, type TreeEntry } from './json-tree';

function byPath(entries: TreeEntry[], ...path: string[]) {
	const e = entries.find((x) => x.path.length === path.length && x.path.every((s, i) => s === path[i]));
	if (!e) throw new Error(`no entry ${JSON.stringify(path)}`);
	return e;
}

describe('flattenJson', () => {
	it('emits pre-order entries with depth and parent links', () => {
		const entries = flattenJson({ a: { b: [1, 2] }, c: 'x' });
		expect(entries.map((e) => e.path.join('/'))).toEqual(['a', 'a/b', 'a/b/0', 'a/b/1', 'c']);
		expect(entries.map((e) => e.depth)).toEqual([0, 1, 2, 2, 0]);
		expect(byPath(entries, 'a', 'b', '1').parent).toBe(byPath(entries, 'a', 'b').index);
		expect(byPath(entries, 'a').end).toBe(4);
		expect(byPath(entries, 'c').isLeaf).toBe(true);
	});

	it('represents a root scalar as one keyless leaf', () => {
		const [e, ...rest] = flattenJson(42);
		expect(rest).toEqual([]);
		expect(e).toMatchObject({ hasKey: false, isLeaf: true, depth: 0, value: 42 });
	});

	it('gives keys containing dots or empty names unique ids and distinct paths', () => {
		const entries = flattenJson({ 'a.b': 1, a: { b: 2 }, '': 3 });
		const ids = entries.map((e) => e.id);
		expect(new Set(ids).size).toBe(ids.length);
		expect(byPath(entries, 'a.b').value).toBe(1);
		expect(byPath(entries, 'a', 'b').value).toBe(2);
		expect(byPath(entries, '').value).toBe(3);
	});

	it('handles arrays far beyond the argument-spread limit', () => {
		const big = Array.from({ length: 400_000 }, (_, i) => i);
		const entries = flattenJson(big);
		expect(entries).toHaveLength(400_000);
		expect(entries[entries.length - 1].value).toBe(399_999);
	});

	it('handles very deep nesting without recursion', () => {
		let v: unknown = 'leaf';
		for (let i = 0; i < 3_000; i++) v = [v];
		const entries = flattenJson(v);
		expect(entries).toHaveLength(3_000);
		expect(entries[entries.length - 1].depth).toBe(2_999);
	});
});

describe('visibleEntries', () => {
	it('hides every descendant of a collapsed node, not only direct children', () => {
		const entries = flattenJson({ a: { b: { c: 1 } }, d: 2 });
		const a = byPath(entries, 'a');
		const visible = visibleEntries(entries, (e) => e.id !== a.id);
		expect(visible.map((e) => e.path.join('.'))).toEqual(['a', 'd']);
	});

	it('shows everything when all nodes are expanded and keeps a collapsed node visible', () => {
		const entries = flattenJson({ a: { b: { c: 1 } } });
		expect(visibleEntries(entries, () => true)).toHaveLength(3);
		const b = byPath(entries, 'a', 'b');
		expect(visibleEntries(entries, (e) => e.id !== b.id).map((e) => e.key)).toEqual(['a', 'b']);
	});

	it('does not leak a collapsed sibling subtree into the next sibling', () => {
		const entries = flattenJson({ a: [1, 2], b: [3] });
		const a = byPath(entries, 'a');
		expect(visibleEntries(entries, (e) => e.id !== a.id).map((e) => e.key)).toEqual(['a', 'b', '0']);
	});
});

describe('searchEntries', () => {
	it('matches keys and leaf values case-insensitively and opens ancestors', () => {
		const entries = flattenJson({ user: { Name: 'Alice' }, other: [1] });
		const { matches, open } = searchEntries(entries, 'alice');
		expect(matches).toEqual([byPath(entries, 'user', 'Name').index]);
		expect([...open]).toEqual([byPath(entries, 'user').index]);
		expect(searchEntries(entries, 'NAME').matches).toEqual([byPath(entries, 'user', 'Name').index]);
	});

	it('does not match synthetic container labels or array indices', () => {
		const entries = flattenJson({ list: [1, 2, 3], obj: { x: 1 } });
		expect(searchEntries(entries, 'items').matches).toEqual([]);
		expect(searchEntries(entries, 'keys').matches).toEqual([]);
		expect(searchEntries(entries, '[3').matches).toEqual([]);
		expect(searchEntries(flattenJson([10, 20]), '1').matches).toEqual([0]); // value "10", not index "1"
	});

	it('matches unquoted string values, numbers, booleans and null', () => {
		const entries = flattenJson({ s: 'say "hi"', n: 1.5, t: true, z: null });
		expect(searchEntries(entries, 'say "hi"').matches).toHaveLength(1);
		expect(searchEntries(entries, '1.5').matches).toHaveLength(1);
		expect(searchEntries(entries, 'true').matches).toHaveLength(1);
		expect(searchEntries(entries, 'null').matches).toHaveLength(1);
	});

	it('returns nothing for a blank query', () => {
		expect(searchEntries(flattenJson({ a: 1 }), '   ').matches).toEqual([]);
	});
});

describe('formatValue', () => {
	it('summarizes containers and quotes strings', () => {
		expect(formatValue([1, 2])).toBe('[2 items]');
		expect(formatValue({ a: 1 })).toBe('{1 keys}');
		expect(formatValue('x')).toBe('"x"');
		expect(formatValue(null)).toBe('null');
	});
});
