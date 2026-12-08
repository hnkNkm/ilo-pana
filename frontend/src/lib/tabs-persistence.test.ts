import { describe, expect, it } from 'vitest';
import { loadTabs, MAX_TABS, saveTabs, TABS_KEY } from './tabs-persistence';
import { emptyDraft, type RequestDraft } from './request-draft';
import { saveWorkingDraft, WORKING_DRAFT_KEY } from './working-draft';

function createStorage(initial: Record<string, string> = {}) {
	const map = new Map(Object.entries(initial));
	return {
		map,
		getItem: (k: string) => map.get(k) ?? null,
		setItem: (k: string, v: string) => void map.set(k, String(v)),
		removeItem: (k: string) => void map.delete(k),
	};
}

const draft = (over: Partial<RequestDraft> = {}): RequestDraft => ({ ...emptyDraft(), url: 'https://e.com/a', ...over });

describe('saveTabs / loadTabs', () => {
	it('round-trips tabs, their dirty flags, origins and the active tab', () => {
		const storage = createStorage();
		saveTabs(
			storage,
			[
				{ draft: draft({ url: 'https://e.com/1' }), dirty: false, savedAs: { collection: 'api', name: 'get-1' } },
				{ draft: draft({ url: 'https://e.com/2', method: 'POST' }), dirty: true, savedAs: null },
			],
			1
		);
		const loaded = loadTabs(storage)!;
		expect(loaded.active).toBe(1);
		expect(loaded.tabs.map((t) => [t.draft.url, t.dirty, t.savedAs?.name ?? null])).toEqual([
			['https://e.com/1', false, 'get-1'],
			['https://e.com/2', true, null],
		]);
		expect(loaded.tabs[1].draft.method).toBe('POST');
	});

	it('masks sensitive headers and keeps no secrets', () => {
		const storage = createStorage();
		saveTabs(storage, [{ draft: draft({ headers: [{ key: 'Authorization', value: 'Bearer secret', enabled: true }] }), dirty: true, savedAs: null }], 0);
		expect(storage.map.get(TABS_KEY)).not.toContain('Bearer secret');
		expect(loadTabs(storage)!.tabs[0].draft.headers[0].value).toBe('');
	});

	it('replaces the old working draft, which is removed once tabs are stored', () => {
		const storage = createStorage();
		saveWorkingDraft(storage, draft({ url: 'https://e.com/old' }), true);
		saveTabs(storage, [{ draft: draft(), dirty: false, savedAs: null }], 0);
		expect(storage.map.has(WORKING_DRAFT_KEY)).toBe(false);
	});
});

describe('loadTabs migration and damaged data', () => {
	it('turns the working draft of earlier versions into one tab', () => {
		const storage = createStorage();
		saveWorkingDraft(storage, draft({ url: 'https://e.com/old' }), true);
		const loaded = loadTabs(storage)!;
		expect(loaded.tabs).toHaveLength(1);
		expect(loaded.tabs[0]).toMatchObject({ dirty: true, savedAs: null });
		expect(loaded.tabs[0].draft.url).toBe('https://e.com/old');
		expect(loaded.active).toBe(0);
	});

	it('prefers stored tabs over the old draft', () => {
		const storage = createStorage();
		saveWorkingDraft(storage, draft({ url: 'https://e.com/old' }), false);
		storage.map.set(TABS_KEY, JSON.stringify({ version: 1, active: 0, tabs: [{ draft: draft({ url: 'https://e.com/new' }), dirty: false }] }));
		expect(loadTabs(storage)!.tabs[0].draft.url).toBe('https://e.com/new');
	});

	it('returns null when there is nothing usable', () => {
		expect(loadTabs(createStorage())).toBeNull();
		expect(loadTabs(null)).toBeNull();
		expect(loadTabs(createStorage({ [TABS_KEY]: '{not json' }))).toBeNull();
		expect(loadTabs(createStorage({ [TABS_KEY]: '{"tabs":[]}' }))).toBeNull();
		expect(loadTabs(createStorage({ [TABS_KEY]: '{"tabs":[null,5,"x"]}' }))).toBeNull();
	});

	it('skips damaged tabs and clamps a bad active index', () => {
		const good = { draft: draft({ url: 'https://e.com/ok' }), dirty: false };
		const storage = createStorage({ [TABS_KEY]: JSON.stringify({ active: 9, tabs: [null, good, 7] }) });
		const loaded = loadTabs(storage)!;
		expect(loaded.tabs).toHaveLength(1);
		expect(loaded.active).toBe(0);
		const negative = createStorage({ [TABS_KEY]: JSON.stringify({ active: -1, tabs: [good] }) });
		expect(loadTabs(negative)!.active).toBe(0);
	});

	it('restores at most MAX_TABS tabs', () => {
		const many = Array.from({ length: MAX_TABS + 5 }, (_, i) => ({ draft: draft({ url: `https://e.com/${i}` }), dirty: false }));
		expect(loadTabs(createStorage({ [TABS_KEY]: JSON.stringify({ active: 0, tabs: many }) }))!.tabs).toHaveLength(MAX_TABS);
	});

	it('survives storage failures', () => {
		const failing = { setItem: () => { throw new Error('quota'); }, removeItem: () => {}, getItem: () => { throw new Error('denied'); } };
		expect(() => saveTabs(failing, [{ draft: draft(), dirty: false, savedAs: null }], 0)).not.toThrow();
		expect(loadTabs(failing)).toBeNull();
	});
});
