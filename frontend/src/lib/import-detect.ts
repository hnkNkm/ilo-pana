// Decides what a dropped/opened file is, from its name and content.

/** True when a drag carries files (as opposed to text or links). */
export function dragHasFiles(types: ReadonlyArray<string> | undefined): boolean {
	return Array.from(types ?? []).includes('Files');
}

export type ImportKind = 'collection' | 'openapi' | 'curl';

/** Largest file the UI will read from a drop (matches the Go-side dialog limit). */
export const MAX_IMPORT_BYTES = 10 * 1024 * 1024;

/**
 * Detects the import type of a file, or returns null when it is not
 * recognizable. YAML is OpenAPI, .sh/.curl are curl commands, JSON is told
 * apart by its top-level keys, and .txt counts as curl when it starts with one.
 */
export function detectImportKind(name: string, content: string): ImportKind | null {
	const ext = name.slice(name.lastIndexOf('.') + 1).toLowerCase();
	switch (ext) {
		case 'yaml':
		case 'yml':
			return 'openapi';
		case 'sh':
		case 'curl':
			return 'curl';
		case 'txt':
			return /^\s*(?:\$\s*)?curl\b/.test(content) ? 'curl' : null;
		case 'json':
			return detectJsonKind(content);
		default:
			return null;
	}
}

function detectJsonKind(content: string): ImportKind | null {
	try {
		const data: unknown = JSON.parse(content);
		if (typeof data !== 'object' || data === null || Array.isArray(data)) return null;
		const obj = data as Record<string, unknown>;
		if ('openapi' in obj || 'swagger' in obj) return 'openapi';
		if (Array.isArray(obj.requests)) return 'collection';
	} catch {
		// not JSON
	}
	return null;
}
