// The open request tabs and which one is shown.

import type { RequestDraft } from '../request-draft';
import { cycleIndex, indexAfterClose, indexForShortcut } from '../tab-model';
import { MAX_TABS, type PersistedTab, type PersistedTabs, type SavedOrigin } from '../tabs-persistence';
import { RequestState } from './request-state.svelte';
import { RequestTab } from './tab.svelte';

export class TabsState {
	all = $state<RequestTab[]>([]);
	activeId = $state('');

	constructor(first: RequestState = new RequestState()) {
		const tab = new RequestTab(first);
		this.all = [tab];
		this.activeId = tab.id;
	}

	get active(): RequestTab {
		return this.all.find((t) => t.id === this.activeId) ?? this.all[0];
	}

	get activeIndex(): number {
		return Math.max(0, this.all.findIndex((t) => t.id === this.activeId));
	}

	get canOpen(): boolean {
		return this.all.length < MAX_TABS;
	}

	/**
	 * Opens a tab right after the active one (blank, or with `draft` loaded and
	 * clean) and shows it unless told otherwise. Null when too many are open.
	 */
	open(draft?: RequestDraft, options: { activate?: boolean; savedAs?: SavedOrigin | null } = {}): RequestTab | null {
		if (!this.canOpen) return null;
		const req = new RequestState();
		if (draft) {
			req.apply(draft);
			req.markClean();
		}
		const tab = new RequestTab(req);
		tab.savedAs = options.savedAs ?? null;
		const at = this.activeIndex + 1;
		this.all = [...this.all.slice(0, at), tab, ...this.all.slice(at)];
		if (options.activate !== false) this.activeId = tab.id;
		return tab;
	}

	/** Closes a tab. The shown tab moves to its neighbour; closing the last tab leaves a blank one. */
	close(id: string): RequestTab | null {
		const index = this.all.findIndex((t) => t.id === id);
		if (index < 0) return null;
		const closed = this.all[index];
		const wasActive = id === this.activeId;
		const rest = this.all.filter((t) => t.id !== id);
		if (rest.length === 0) {
			const blank = new RequestTab();
			this.all = [blank];
			this.activeId = blank.id;
			return closed;
		}
		this.all = rest;
		if (wasActive) this.activeId = rest[indexAfterClose(index, rest.length + 1)].id;
		return closed;
	}

	activate(id: string) {
		if (this.all.some((t) => t.id === id)) this.activeId = id;
	}

	/** Shows the Nth tab (1-based; 9 is the last), if there is one. */
	activateNumber(n: number) {
		const index = indexForShortcut(n, this.all.length);
		if (index !== null) this.activeId = this.all[index].id;
	}

	/** Shows the next (+1) or previous (-1) tab, wrapping around. */
	cycle(delta: number) {
		this.activeId = this.all[cycleIndex(this.activeIndex, delta, this.all.length)].id;
	}

	/** What to persist: every tab's draft, dirtiness and origin. */
	snapshot(): PersistedTab[] {
		return this.all.map((t) => ({ draft: t.req.snapshot(), dirty: t.req.isDirty, savedAs: t.savedAs }));
	}

	/** Replaces the tabs with stored ones. Unsaved ones stay flagged as unsaved. */
	restore(stored: PersistedTabs) {
		const tabs = stored.tabs.map((p) => {
			const tab = new RequestTab();
			tab.req.restoreWorking({ draft: p.draft, dirty: p.dirty });
			tab.savedAs = p.savedAs;
			return tab;
		});
		if (tabs.length === 0) return;
		this.all = tabs;
		this.activeId = tabs[Math.min(Math.max(0, stored.active), tabs.length - 1)].id;
	}
}

export const tabs = new TabsState();
