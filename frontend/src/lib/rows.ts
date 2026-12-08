// Row helpers shared by every key/value style table in the GUI.

export interface KeyValueRow {
	id: string;
	key: string;
	value: string;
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

export function newKeyValueRow(key = '', value = ''): KeyValueRow {
	return { id: newRowId(), key, value };
}
