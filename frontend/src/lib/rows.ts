// Row helpers shared by every key/value style table in the GUI.

export interface KeyValueRow {
	id: string;
	key: string;
	value: string;
	/** Tables that can switch rows off set this; absent means enabled. */
	enabled?: boolean;
}

export interface ParamRow extends KeyValueRow {
	enabled: boolean;
}

export function newRowId(): string {
	return crypto.randomUUID();
}

/** Returns the rows with an id on each; rows that already have one are kept as-is. */
export function ensureRowIds<T extends object>(rows: T[]): Array<T & { id: string }> {
	return rows.map((row) => {
		const r = row as T & { id?: string };
		return r.id ? (r as T & { id: string }) : { ...row, id: newRowId() };
	});
}

/**
 * Names used by more than one enabled row, compared case-insensitively and
 * trimmed (header names are case-insensitive). Returned lower-cased.
 */
export function duplicateKeys(rows: ReadonlyArray<{ key: string; enabled?: boolean }>): Set<string> {
	const seen = new Set<string>();
	const duplicates = new Set<string>();
	for (const row of rows) {
		const key = row.key?.trim().toLowerCase();
		if (!key || row.enabled === false) continue;
		if (seen.has(key)) duplicates.add(key);
		seen.add(key);
	}
	return duplicates;
}

export function newKeyValueRow(key = '', value = ''): KeyValueRow {
	return { id: newRowId(), key, value, enabled: true };
}
