// Request history persistence. Storage is injected so the logic is testable
// without a browser; pass `localStorage` from the GUI.

import { draftFromUnknown, maskSensitiveHeaders, type RequestDraft } from './request-draft';

/** How a recorded request ended: the HTTP status code, 'error' when no response arrived, or 'cancelled'. */
export interface HistoryOutcome {
	status: number | 'error' | 'cancelled';
	elapsedMs: number;
}

export interface HistoryEntry extends RequestDraft {
	timestamp: number;
	/** Absent for entries recorded before outcomes were tracked. */
	outcome?: HistoryOutcome;
}

export const HISTORY_KEY = 'ilo-pana-request-history';
export const HISTORY_MAX = 10;

function parseOutcome(raw: unknown): HistoryOutcome | undefined {
	if (typeof raw !== 'object' || raw === null) return undefined;
	const o = raw as Record<string, unknown>;
	const status = o.status === 'error' || o.status === 'cancelled' || typeof o.status === 'number' ? o.status : undefined;
	if (status === undefined || typeof o.elapsedMs !== 'number') return undefined;
	return { status, elapsedMs: o.elapsedMs };
}

/** Reads and normalizes persisted history entries. */
export function loadHistory(storage: Pick<Storage, 'getItem'> | null | undefined): HistoryEntry[] {
	try {
		const raw = storage?.getItem(HISTORY_KEY);
		if (!raw) return [];
		const parsed = JSON.parse(raw);
		if (!Array.isArray(parsed)) return [];
		return parsed.flatMap((item): HistoryEntry[] => {
			const draft = draftFromUnknown(item);
			if (!draft) return [];
			const src = item as Record<string, unknown>;
			const entry: HistoryEntry = { ...draft, timestamp: typeof src.timestamp === 'number' ? src.timestamp : 0 };
			const outcome = parseOutcome(src.outcome);
			if (outcome) entry.outcome = outcome;
			return [entry];
		});
	} catch {
		return [];
	}
}

/**
 * Prepends a draft as the newest history entry. History is automatic, so
 * secrets are masked, entries are deduplicated by method + URL (latest wins),
 * and the list is capped at HISTORY_MAX.
 */
export function addHistoryEntry(
	entries: HistoryEntry[],
	draft: RequestDraft,
	now: number = Date.now(),
	outcome?: HistoryOutcome
): HistoryEntry[] {
	const entry: HistoryEntry = { ...draft, headers: maskSensitiveHeaders(draft.headers), timestamp: now };
	if (outcome) entry.outcome = outcome;
	const filtered = entries.filter((h) => !(h.method === entry.method && h.url === entry.url));
	return [entry, ...filtered].slice(0, HISTORY_MAX);
}

/** Persists the history list (silently ignores storage failures). */
export function saveHistory(entries: HistoryEntry[], storage: Pick<Storage, 'setItem'> | null | undefined): void {
	try {
		storage?.setItem(HISTORY_KEY, JSON.stringify(entries));
	} catch {
		// localStorage unavailable (private mode etc.) - history just won't persist
	}
}

/** Removes all persisted history. */
export function clearHistory(storage: Pick<Storage, 'removeItem'> | null | undefined): void {
	try {
		storage?.removeItem(HISTORY_KEY);
	} catch {
		// ignore
	}
}
