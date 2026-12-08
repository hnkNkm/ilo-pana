// Pure helpers for deciding when a collection action would overwrite data.

interface NamedRequests {
	name: string;
	requests: ReadonlyArray<{ name: string }>;
}

/** The "name" of an exported collection JSON, or null when it cannot be read. */
export function collectionNameFromJson(json: string): string | null {
	try {
		const data: unknown = JSON.parse(json);
		if (typeof data === 'object' && data !== null && typeof (data as { name?: unknown }).name === 'string') {
			const name = (data as { name: string }).name.trim();
			return name || null;
		}
	} catch {
		// not JSON: the backend reports the real error
	}
	return null;
}

/** True when saving `requestName` into `collectionName` would replace an existing request. */
export function wouldOverwriteRequest(collections: ReadonlyArray<NamedRequests>, collectionName: string, requestName: string): boolean {
	const collection = collectionName.trim();
	const request = requestName.trim();
	if (!collection || !request) return false;
	return collections.some((c) => c.name === collection && c.requests.some((r) => r.name === request));
}

/** True when importing a collection called `name` would replace an existing one. */
export function wouldReplaceCollection(collections: ReadonlyArray<{ name: string }>, name: string | null): boolean {
	return name !== null && collections.some((c) => c.name === name);
}

export interface CollectionOption {
	kind: 'existing' | 'new';
	name: string;
}

/**
 * The choices for a collection field: existing collections containing what was
 * typed (prefix matches first) and, when the text names no existing
 * collection, a "create" choice for it.
 */
export function collectionOptions(collections: ReadonlyArray<{ name: string }>, typed: string, limit = 8): CollectionOption[] {
	const q = typed.trim();
	const lower = q.toLowerCase();
	const names = collections.map((c) => c.name);
	const starts = names.filter((n) => n.toLowerCase().startsWith(lower));
	const contains = lower ? names.filter((n) => !n.toLowerCase().startsWith(lower) && n.toLowerCase().includes(lower)) : [];
	const options: CollectionOption[] = [...starts, ...contains].slice(0, limit).map((name) => ({ kind: 'existing', name }));
	if (q && !names.includes(q)) options.push({ kind: 'new', name: q });
	return options;
}

export interface SaveNotice {
	kind: 'overwrite' | 'new-collection' | 'add' | 'none';
	text: string;
}

/** What saving `requestName` into `collectionName` will do, in words, before the user presses Save. */
export function saveNotice(collections: ReadonlyArray<NamedRequests>, collectionName: string, requestName: string): SaveNotice {
	const collection = collectionName.trim();
	const name = requestName.trim();
	if (!collection) return { kind: 'none', text: '' };
	const existing = collections.find((c) => c.name === collection);
	if (!existing) return { kind: 'new-collection', text: `A new collection "${collection}" will be created.` };
	if (name && existing.requests.some((r) => r.name === name)) {
		return { kind: 'overwrite', text: `"${collection}" already has a request named "${name}". Saving replaces it.` };
	}
	return name ? { kind: 'add', text: `Adds "${name}" to "${collection}".` } : { kind: 'none', text: '' };
}
