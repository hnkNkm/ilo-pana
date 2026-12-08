// Pure logic behind the JSON tree viewer: flattening a parsed JSON value into
// a pre-order entry list, deciding which entries are visible given collapsed
// nodes, and searching keys/leaf values. No DOM or Svelte dependencies.

export interface TreeEntry {
	/** Position in the pre-order list; the entry's subtree is [index + 1, end). */
	index: number;
	/** Unique and stable for a given location in the document (JSON-encoded path). */
	id: string;
	/** Path segments from the root. Segments are never joined, so keys containing "." cannot collide. */
	path: string[];
	/** Object key or array index as text; '' for a root scalar. */
	key: string;
	/** False for a root scalar, which has no key to display. */
	hasKey: boolean;
	/** True when the key is an array index (not searchable, not a real name). */
	isIndex: boolean;
	value: unknown;
	depth: number;
	isLeaf: boolean;
	/** Index of the parent entry, or -1 at the top level. */
	parent: number;
	/** Index of the first entry after this entry's subtree. */
	end: number;
	/** 1-based position among its siblings and their count (for aria-posinset/aria-setsize). */
	setPos: number;
	setSize: number;
}

function isContainer(v: unknown): v is object {
	return v !== null && typeof v === 'object';
}

interface Frame {
	container: unknown;
	keys: string[] | null; // null for arrays
	length: number;
	next: number;
	entryIndex: number;
	idPrefix: string;
	path: string[];
	depth: number;
}

function openFrame(container: object, entryIndex: number, idPrefix: string, path: string[], depth: number): Frame {
	if (Array.isArray(container)) {
		return { container, keys: null, length: container.length, next: 0, entryIndex, idPrefix, path, depth };
	}
	const keys = Object.keys(container);
	return { container, keys, length: keys.length, next: 0, entryIndex, idPrefix, path, depth };
}

/**
 * Flattens a JSON value into pre-order entries. Iterative (no recursion, no
 * argument spreading), so very large arrays and deep documents are safe.
 */
export function flattenJson(root: unknown): TreeEntry[] {
	const out: TreeEntry[] = [];
	if (!isContainer(root)) {
		out.push({
			index: 0,
			id: '[]',
			path: [],
			key: '',
			hasKey: false,
			isIndex: false,
			value: root,
			depth: 0,
			isLeaf: true,
			parent: -1,
			end: 1,
			setPos: 1,
			setSize: 1,
		});
		return out;
	}

	const stack: Frame[] = [openFrame(root, -1, '', [], 0)];
	while (stack.length > 0) {
		const frame = stack[stack.length - 1];
		if (frame.next >= frame.length) {
			stack.pop();
			if (frame.entryIndex >= 0) out[frame.entryIndex].end = out.length;
			continue;
		}
		const i = frame.next++;
		const key = frame.keys ? frame.keys[i] : String(i);
		const item = frame.keys
			? (frame.container as Record<string, unknown>)[key]
			: (frame.container as unknown[])[i];
		const path = frame.path.concat(key);
		const id = `${frame.idPrefix}/${JSON.stringify(key)}`;
		const leaf = !isContainer(item);
		const index = out.length;
		out.push({
			index,
			id,
			path,
			key,
			hasKey: true,
			isIndex: frame.keys === null,
			value: item,
			depth: frame.depth,
			isLeaf: leaf,
			parent: frame.entryIndex,
			end: index + 1,
			setPos: i + 1,
			setSize: frame.length,
		});
		if (!leaf) stack.push(openFrame(item as object, index, id, path, frame.depth + 1));
	}
	return out;
}

/**
 * Entries that should be shown, in one pass: the subtree of a node that is
 * not expanded is skipped entirely, so collapsing an ancestor hides all of
 * its descendants, not only its direct children.
 */
export function visibleEntries(entries: TreeEntry[], isExpanded: (entry: TreeEntry) => boolean): TreeEntry[] {
	const out: TreeEntry[] = [];
	let i = 0;
	while (i < entries.length) {
		const e = entries[i];
		out.push(e);
		i = !e.isLeaf && !isExpanded(e) ? e.end : i + 1;
	}
	return out;
}

/** Text used for displaying a value (containers show a size summary). */
export function formatValue(v: unknown): string {
	if (v === null) return 'null';
	if (typeof v === 'string') return JSON.stringify(v);
	if (typeof v === 'number' || typeof v === 'boolean') return String(v);
	if (Array.isArray(v)) return `[${v.length} items]`;
	return `{${Object.keys(v as object).length} keys}`;
}

/** Text a leaf value is searched by (strings unquoted, no container summaries). */
function leafSearchText(v: unknown): string {
	if (v === null) return 'null';
	return typeof v === 'string' ? v : String(v);
}

export interface SearchResult {
	/** Indices of matching entries, in document order. */
	matches: number[];
	/** Indices of the matching entries' ancestors; these stay open while searching. */
	open: Set<number>;
}

const NO_MATCHES: SearchResult = { matches: [], open: new Set() };

/**
 * Case-insensitive search over object keys and leaf values. Array indices and
 * the synthetic "[N items]" / "{N keys}" labels are not searched.
 */
export function searchEntries(entries: TreeEntry[], query: string): SearchResult {
	const q = query.trim().toLowerCase();
	if (!q) return NO_MATCHES;
	const matches: number[] = [];
	const open = new Set<number>();
	for (const e of entries) {
		const keyHit = e.hasKey && !e.isIndex && e.key.toLowerCase().includes(q);
		const valueHit = e.isLeaf && leafSearchText(e.value).toLowerCase().includes(q);
		if (!keyHit && !valueHit) continue;
		matches.push(e.index);
		for (let p = e.parent; p >= 0 && !open.has(p); p = entries[p].parent) open.add(p);
	}
	return { matches, open };
}
