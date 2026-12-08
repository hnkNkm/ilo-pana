import { describe, expect, it } from 'vitest';
import {
	addHistoryEntry,
	clearHistory,
	filterHistory,
	groupHistoryByDay,
	HISTORY_KEY,
	loadHistory,
	removeHistoryEntry,
	saveHistory,
	type HistoryEntry,
} from './history';
import { DRAFT_VERSION, emptyDraft, type RequestDraft } from './request-draft';

function createStorage(initial: Record<string, string> = {}): Pick<Storage, 'getItem' | 'setItem' | 'removeItem'> {
	const map = new Map(Object.entries(initial));
	return {
		getItem: (k) => map.get(k) ?? null,
		setItem: (k, v) => void map.set(k, String(v)),
		removeItem: (k) => void map.delete(k),
	};
}

function draft(overrides: Partial<RequestDraft> = {}): RequestDraft {
	return { ...emptyDraft(), url: 'https://example.com/api', ...overrides };
}

describe('loadHistory', () => {
	it('returns [] when storage is empty', () => {
		expect(loadHistory(createStorage())).toEqual([]);
	});

	it('returns [] when storage is undefined', () => {
		expect(loadHistory(undefined)).toEqual([]);
	});

	it('returns [] on corrupt JSON', () => {
		expect(loadHistory(createStorage({ [HISTORY_KEY]: '{not json' }))).toEqual([]);
	});

	it('returns [] when the stored value is not an array', () => {
		expect(loadHistory(createStorage({ [HISTORY_KEY]: '{"a":1}' }))).toEqual([]);
	});

	it('loads v1 entries with their timestamps', () => {
		const stored = [{ ...draft({ method: 'POST' }), timestamp: 1234 }];
		const loaded = loadHistory(createStorage({ [HISTORY_KEY]: JSON.stringify(stored) }));
		expect(loaded).toEqual([{ ...stored[0], version: DRAFT_VERSION }]);
		expect(loaded[0].timestamp).toBe(1234);
	});

	it('fills defaults for legacy entries (no version field)', () => {
		const legacy = { method: 'PATCH', url: 'https://legacy.example.com/x', headers: [{ key: 'Accept', value: 'text/plain' }] };
		const loaded = loadHistory(createStorage({ [HISTORY_KEY]: JSON.stringify([legacy]) }));
		expect(loaded).toHaveLength(1);
		expect(loaded[0].method).toBe('PATCH');
		expect(loaded[0].url).toBe('https://legacy.example.com/x');
		expect(loaded[0].headers).toEqual([{ key: 'Accept', value: 'text/plain', enabled: true }]);
		expect(loaded[0].bodyFormat).toBe('raw');
		expect(loaded[0].assertions).toEqual([]);
	});

	it('keeps timestamps aligned when invalid elements are interleaved', () => {
		const stored = [
			{ method: 'GET', url: 'https://a.example', timestamp: 1 },
			null,
			'junk',
			{ method: 'POST', url: 'https://b.example', timestamp: 2 },
			42,
			{ method: 'PUT', url: 'https://c.example' },
		];
		const loaded = loadHistory(createStorage({ [HISTORY_KEY]: JSON.stringify(stored) }));
		expect(loaded.map((e) => [e.url, e.timestamp])).toEqual([
			['https://a.example', 1],
			['https://b.example', 2],
			['https://c.example', 0],
		]);
	});

	it('restores a valid outcome and ignores a malformed one', () => {
		const stored = [
			{ ...draft({ url: 'https://a.example' }), timestamp: 1, outcome: { status: 404, elapsedMs: 12 } },
			{ ...draft({ url: 'https://b.example' }), timestamp: 2, outcome: { status: 'error', elapsedMs: 5 } },
			{ ...draft({ url: 'https://c.example' }), timestamp: 3, outcome: { status: 'boom' } },
			{ ...draft({ url: 'https://d.example' }), timestamp: 4, outcome: { status: 'cancelled', elapsedMs: 9 } },
		];
		const loaded = loadHistory(createStorage({ [HISTORY_KEY]: JSON.stringify(stored) }));
		expect(loaded.map((e) => e.outcome)).toEqual([{ status: 404, elapsedMs: 12 }, { status: 'error', elapsedMs: 5 }, undefined, { status: 'cancelled', elapsedMs: 9 }]);
	});

	it('drops entries that are not objects', () => {
		const stored = [{ method: 'GET', url: 'https://a.example', timestamp: 1 }, null, 'junk', 42];
		const loaded = loadHistory(createStorage({ [HISTORY_KEY]: JSON.stringify(stored) }));
		expect(loaded).toHaveLength(1);
	});
});

describe('addHistoryEntry', () => {
	it('prepends the newest entry', () => {
		const old = { ...draft({ url: 'https://a.example' }), timestamp: 1 };
		const next = addHistoryEntry([old], draft({ url: 'https://b.example' }), 2);
		expect(next).toHaveLength(2);
		expect(next[0].url).toBe('https://b.example');
		expect(next[0].timestamp).toBe(2);
	});

	it('records the outcome of the request, including failures', () => {
		const ok = addHistoryEntry([], draft(), 1, { status: 200, elapsedMs: 42 });
		expect(ok[0].outcome).toEqual({ status: 200, elapsedMs: 42 });
		const failed = addHistoryEntry(ok, draft({ url: 'https://down.example' }), 2, { status: 'error', elapsedMs: 3 });
		expect(failed[0].outcome).toEqual({ status: 'error', elapsedMs: 3 });
		expect(addHistoryEntry([], draft(), 3)[0]).not.toHaveProperty('outcome');
	});

	it('masks sensitive headers', () => {
		const d = draft({
			headers: [
				{ key: 'Authorization', value: 'Bearer secret', enabled: true },
				{ key: 'Accept', value: 'application/json', enabled: true },
			],
		});
		const next = addHistoryEntry([], d, 1);
		expect(next[0].headers).toEqual([
			{ key: 'Authorization', value: '', enabled: true },
			{ key: 'Accept', value: 'application/json', enabled: true },
		]);
	});

	it('does not mutate the input draft or entries', () => {
		const d = draft({ headers: [{ key: 'Authorization', value: 'secret', enabled: true }] });
		const entries: HistoryEntry[] = [];
		addHistoryEntry(entries, d, 1);
		expect(d.headers[0].value).toBe('secret');
		expect(entries).toHaveLength(0);
	});

	it('deduplicates by method + URL (latest wins)', () => {
		const first = { ...draft({ method: 'GET', url: 'https://a.example' }), timestamp: 1 };
		const second = addHistoryEntry([first], draft({ method: 'GET', url: 'https://a.example' }), 2);
		expect(second).toHaveLength(1);
		expect(second[0].timestamp).toBe(2);
	});
});

describe('saveHistory / clearHistory', () => {
	it('round-trips through storage', () => {
		const storage = createStorage();
		const entries: HistoryEntry[] = [{ ...draft(), timestamp: 5 }];
		saveHistory(entries, storage);
		expect(loadHistory(storage)).toEqual(entries);
	});

	it('clearHistory removes the stored key', () => {
		const storage = createStorage({ [HISTORY_KEY]: '[]' });
		clearHistory(storage);
		expect(loadHistory(storage)).toEqual([]);
	});

	it('survives storage failures silently', () => {
		const failing = {
			getItem: () => {
				throw new Error('denied');
			},
			setItem: () => {
				throw new Error('denied');
			},
			removeItem: () => {
				throw new Error('denied');
			},
		};
		expect(loadHistory(failing)).toEqual([]);
		expect(() => saveHistory([], failing)).not.toThrow();
		expect(() => clearHistory(failing)).not.toThrow();
	});
});

describe('history size', () => {
	it('keeps the 50 most recent requests', () => {
		let entries: HistoryEntry[] = [];
		for (let i = 0; i < 60; i++) entries = addHistoryEntry(entries, draft({ url: `https://e.com/${i}` }), i + 1);
		expect(entries).toHaveLength(50);
		expect(entries[0].url).toBe('https://e.com/59');
		expect(entries[49].url).toBe('https://e.com/10');
	});
});

function entry(method: string, url: string, timestamp: number, status?: number | 'error' | 'cancelled'): HistoryEntry {
	return { ...draft({ method, url }), timestamp, ...(status === undefined ? {} : { outcome: { status, elapsedMs: 5 } }) };
}

describe('removeHistoryEntry', () => {
	it('drops only the entry for that method and URL', () => {
		const list = [entry('GET', 'https://a', 3), entry('POST', 'https://a', 2), entry('GET', 'https://b', 1)];
		expect(removeHistoryEntry(list, list[0]).map((e) => `${e.method} ${e.url}`)).toEqual(['POST https://a', 'GET https://b']);
	});
});

describe('filterHistory', () => {
	const list = [
		entry('GET', 'https://api.example.com/pets', 5, 200),
		entry('POST', 'https://api.example.com/pets', 4, 404),
		entry('DELETE', 'https://other.test/x', 3, 'error'),
		entry('GET', 'https://other.test/y', 2, 'cancelled'),
		entry('GET', 'https://old.test/z', 1),
	];
	const urls = (f: string) => filterHistory(list, f).map((e) => e.url.replace('https://', ''));

	it('returns everything for an empty filter', () => {
		expect(filterHistory(list, '')).toBe(list);
		expect(filterHistory(list, '   ')).toBe(list);
	});

	it('matches method, URL and status, case-insensitively', () => {
		expect(urls('post')).toEqual(['api.example.com/pets']);
		expect(urls('OTHER.test')).toEqual(['other.test/x', 'other.test/y']);
		expect(urls('404')).toEqual(['api.example.com/pets']);
		expect(urls('error')).toEqual(['other.test/x']);
		expect(urls('cancelled')).toEqual(['other.test/y']);
	});

	it('matches status classes', () => {
		expect(urls('2xx')).toEqual(['api.example.com/pets']);
		expect(urls('4xx')).toEqual(['api.example.com/pets']);
		expect(urls('5xx')).toEqual([]);
	});

	it('requires every word to match, in any field', () => {
		expect(urls('get other')).toEqual(['other.test/y']);
		expect(urls('get 200')).toEqual(['api.example.com/pets']);
		expect(urls('nothing')).toEqual([]);
	});

	it('entries recorded without an outcome still match by method and URL', () => {
		expect(urls('old')).toEqual(['old.test/z']);
		expect(urls('200 old')).toEqual([]);
	});
});

describe('groupHistoryByDay', () => {
	const at = (y: number, m: number, d: number, h = 12) => new Date(y, m - 1, d, h).getTime();
	const now = at(2026, 12, 8, 15);
	const label = (d: Date, withYear: boolean) => `${d.getMonth() + 1}/${d.getDate()}${withYear ? `/${d.getFullYear()}` : ''}`;

	it('groups by local day, names today and yesterday and keeps the order', () => {
		const list = [
			entry('GET', 'https://a', at(2026, 12, 8, 14)),
			entry('GET', 'https://b', at(2026, 12, 8, 9)),
			entry('GET', 'https://c', at(2026, 12, 7, 23)),
			entry('GET', 'https://d', at(2026, 12, 1)),
			entry('GET', 'https://e', at(2025, 11, 30)),
		];
		const days = groupHistoryByDay(list, now, label);
		expect(days.map((d) => [d.label, d.entries.map((e) => e.url.slice(8))])).toEqual([
			['Today', ['a', 'b']],
			['Yesterday', ['c']],
			['12/1', ['d']],
			['11/30/2025', ['e']],
		]);
		expect(days[0].key).toBe('2026-12-08');
	});

	it('puts entries without a recorded time in a final Earlier group', () => {
		const days = groupHistoryByDay([entry('GET', 'https://a', 0), entry('GET', 'https://b', at(2026, 12, 8))], now, label);
		expect(days.map((d) => d.label)).toEqual(['Today', 'Earlier']);
		expect(groupHistoryByDay([], now)).toEqual([]);
	});

	it('uses a readable default label for older days', () => {
		const [day] = groupHistoryByDay([entry('GET', 'https://a', at(2026, 6, 1))], now);
		expect(day.label).toMatch(/Jun|1/);
		expect(day.label).not.toBe('Today');
	});
});
