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
