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
export const HISTORY_MAX = 50;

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

/** Whether two entries are the same request (history keeps one entry per method + URL). */
export function sameRequest(a: Pick<HistoryEntry, 'method' | 'url'>, b: Pick<HistoryEntry, 'method' | 'url'>): boolean {
	return a.method === b.method && a.url === b.url;
}

/** The list without `target`. */
export function removeHistoryEntry(entries: HistoryEntry[], target: Pick<HistoryEntry, 'method' | 'url'>): HistoryEntry[] {
	return entries.filter((e) => !sameRequest(e, target));
}

function statusText(outcome: HistoryOutcome | undefined): string {
	return outcome === undefined ? '' : String(outcome.status);
}

/**
 * Entries matching every word of the filter (case-insensitive): a word matches
 * the method, the URL, the status (`404`, `error`, `cancelled`) or a status
 * class (`2xx`, `4xx`).
 */
export function filterHistory(entries: HistoryEntry[], filter: string): HistoryEntry[] {
	const words = filter.toLowerCase().split(/\s+/).filter(Boolean);
	if (words.length === 0) return entries;
	return entries.filter((e) => {
		const status = statusText(e.outcome).toLowerCase();
		const code = e.outcome && typeof e.outcome.status === 'number' ? e.outcome.status : null;
		return words.every((w) => {
			if (e.method.toLowerCase().includes(w) || e.url.toLowerCase().includes(w) || (status !== '' && status.includes(w))) return true;
			const cls = /^([1-5])xx$/.exec(w);
			return cls !== null && code !== null && Math.floor(code / 100) === Number(cls[1]);
		});
	});
}

export interface HistoryDay {
	/** Local date as YYYY-MM-DD, or "unknown" for entries recorded without a time. */
	key: string;
	label: string;
	entries: HistoryEntry[];
}

function dayKey(ts: number): string {
	const d = new Date(ts);
	return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

function defaultDayLabel(d: Date, withYear: boolean): string {
	return d.toLocaleDateString(undefined, { weekday: 'short', month: 'short', day: 'numeric', ...(withYear ? { year: 'numeric' } : {}) });
}

/**
 * Entries grouped by local calendar day, in the order given (newest first
 * stays newest first). Today and yesterday are named; entries without a
 * recorded time form an "Earlier" group at the end.
 */
export function groupHistoryByDay(
	entries: HistoryEntry[],
	now: number = Date.now(),
	formatDay: (d: Date, withYear: boolean) => string = defaultDayLabel
): HistoryDay[] {
	const today = dayKey(now);
	const yesterday = dayKey(now - 24 * 3600 * 1000);
	const thisYear = new Date(now).getFullYear();
	const days: HistoryDay[] = [];
	const unknown: HistoryDay = { key: 'unknown', label: 'Earlier', entries: [] };
	for (const entry of entries) {
		if (!entry.timestamp) {
			unknown.entries.push(entry);
			continue;
		}
		const key = dayKey(entry.timestamp);
		let day = days.find((d) => d.key === key);
		if (!day) {
			const date = new Date(entry.timestamp);
			const label = key === today ? 'Today' : key === yesterday ? 'Yesterday' : formatDay(date, date.getFullYear() !== thisYear);
			day = { key, label, entries: [] };
			days.push(day);
		}
		day.entries.push(entry);
	}
	if (unknown.entries.length > 0) days.push(unknown);
	return days;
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
