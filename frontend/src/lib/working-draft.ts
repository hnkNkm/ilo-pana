// The editor's working draft: persisted (debounced) so a restart does not
// lose unsent edits, and compared against a baseline to know when loading
// another request would discard changes.
//
// Secrets follow the history policy: sensitive header values are masked and
// auth secrets / file contents are never part of a draft.

import { draftFromUnknown, maskSensitiveHeaders, serializeDraft, type RequestDraft } from './request-draft';

export const WORKING_DRAFT_KEY = 'ilo-pana-working-draft';

export interface WorkingDraft {
	draft: RequestDraft;
	/** Whether the draft had unsaved changes when it was stored. */
	dirty: boolean;
}

/** Stable identity of a draft's content. */
export function draftKey(draft: RequestDraft): string {
	return serializeDraft(draft);
}

/** `baseline === null` means "no known clean state" (e.g. restored unsaved work). */
export function draftIsDirty(baseline: string | null, current: RequestDraft): boolean {
	return baseline === null || draftKey(current) !== baseline;
}

export function saveWorkingDraft(storage: Pick<Storage, 'setItem'> | null | undefined, draft: RequestDraft, dirty: boolean): void {
	try {
		const stored = { draft: { ...draft, headers: maskSensitiveHeaders(draft.headers) }, dirty };
		storage?.setItem(WORKING_DRAFT_KEY, JSON.stringify(stored));
	} catch {
		// storage unavailable: the draft just won't survive a restart
	}
}

export function loadWorkingDraft(storage: Pick<Storage, 'getItem'> | null | undefined): WorkingDraft | null {
	try {
		const raw = storage?.getItem(WORKING_DRAFT_KEY);
		if (!raw) return null;
		const parsed: unknown = JSON.parse(raw);
		if (typeof parsed !== 'object' || parsed === null) return null;
		const draft = draftFromUnknown((parsed as { draft?: unknown }).draft);
		if (!draft) return null;
		return { draft, dirty: (parsed as { dirty?: unknown }).dirty === true };
	} catch {
		return null;
	}
}
