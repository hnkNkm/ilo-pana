// Counts shown on the request tabs.

/** Rows that will actually be sent: a non-blank name and (when the row can be disabled) enabled. */
export function countActiveRows(rows: ReadonlyArray<{ key: string; enabled?: boolean }>): number {
	return rows.filter((r) => r.key.trim() !== '' && r.enabled !== false).length;
}
