// Open request tabs, persisted so a restart brings them back. Secrets follow
// the working-draft policy: sensitive header values are masked, auth secrets
// and file contents are never part of a draft. The single working draft of
// earlier versions is migrated into one tab.

import { draftFromUnknown, maskSensitiveHeaders, type RequestDraft } from './request-draft';
import { loadWorkingDraft, WORKING_DRAFT_KEY } from './working-draft';

export const TABS_KEY = 'ilo-pana-tabs';
/** Most tabs open at once (also bounds what is restored). */
export const MAX_TABS = 20;

export interface SavedOrigin {
	collection: string;
	name: string;
}

export interface PersistedTab {
	draft: RequestDraft;
	/** Whether the tab had unsaved changes when it was stored. */
	dirty: boolean;
	/** The collection request it was loaded from or last saved as. */
	savedAs: SavedOrigin | null;
}

export interface PersistedTabs {
	tabs: PersistedTab[];
	/** Index of the tab that was shown. */
	active: number;
}

export function saveTabs(storage: Pick<Storage, 'setItem' | 'removeItem'> | null | undefined, tabs: PersistedTab[], active: number): void {
	try {
		const stored = {
			version: 1,
			active,
			tabs: tabs.map((t) => ({ draft: { ...t.draft, headers: maskSensitiveHeaders(t.draft.headers) }, dirty: t.dirty, savedAs: t.savedAs })),
		};
		storage?.setItem(TABS_KEY, JSON.stringify(stored));
		// the tabs replace the single working draft of earlier versions
		storage?.removeItem(WORKING_DRAFT_KEY);
	} catch {
		// storage unavailable: the tabs just won't survive a restart
	}
}

function parseOrigin(raw: unknown): SavedOrigin | null {
	if (typeof raw !== 'object' || raw === null) return null;
	const o = raw as Record<string, unknown>;
	return typeof o.collection === 'string' && typeof o.name === 'string' && o.name !== '' ? { collection: o.collection, name: o.name } : null;
}

/** The stored tabs; the old working draft becomes one tab; null when there is nothing to restore. */
export function loadTabs(storage: Pick<Storage, 'getItem'> | null | undefined): PersistedTabs | null {
	try {
		const raw = storage?.getItem(TABS_KEY);
		if (raw) {
			const parsed: unknown = JSON.parse(raw);
			const list = typeof parsed === 'object' && parsed !== null ? (parsed as { tabs?: unknown }).tabs : undefined;
			if (Array.isArray(list)) {
				const tabs = list.slice(0, MAX_TABS).flatMap((item): PersistedTab[] => {
					if (typeof item !== 'object' || item === null) return [];
					const src = item as Record<string, unknown>;
					const draft = draftFromUnknown(src.draft);
					return draft ? [{ draft, dirty: src.dirty === true, savedAs: parseOrigin(src.savedAs) }] : [];
				});
				if (tabs.length > 0) {
					const active = (parsed as { active?: unknown }).active;
					return { tabs, active: typeof active === 'number' && active >= 0 && active < tabs.length ? Math.floor(active) : 0 };
				}
			}
		}
		const legacy = loadWorkingDraft(storage);
		return legacy ? { tabs: [{ draft: legacy.draft, dirty: legacy.dirty, savedAs: null }], active: 0 } : null;
	} catch {
		return null;
	}
}
