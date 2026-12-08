import { describe, expect, it } from 'vitest';
import { emptyDraft } from '../request-draft';
import { MAX_TABS } from '../tabs-persistence';
import { RequestState } from './request-state.svelte';
import { TabsState } from './tabs.svelte';

function tabsWith(urls: string[]): TabsState {
	const first = new RequestState();
	first.url = urls[0] ?? '';
	first.markClean();
	const tabs = new TabsState(first);
	for (const url of urls.slice(1)) tabs.open({ ...emptyDraft(), url });
	return tabs;
}

const urls = (tabs: TabsState) => tabs.all.map((t) => t.req.url);

describe('opening tabs', () => {
	it('starts with one blank tab', () => {
		const tabs = new TabsState();
		expect(tabs.all).toHaveLength(1);
		expect(tabs.active).toBe(tabs.all[0]);
		expect(tabs.active.title).toBe('New request');
		expect(tabs.active.isDirty).toBe(false);
	});

	it('opens next to the active tab and shows it, with its own state', () => {
		const tabs = tabsWith(['https://e.com/a', 'https://e.com/b']);
		tabs.activate(tabs.all[0].id);
		const opened = tabs.open({ ...emptyDraft(), url: 'https://e.com/c' })!;
		expect(urls(tabs)).toEqual(['https://e.com/a', 'https://e.com/c', 'https://e.com/b']);
		expect(tabs.active).toBe(opened);
		expect(opened.isDirty).toBe(false);
		expect(tabs.all[0].req).not.toBe(opened.req);
	});

	it('can open in the background and records where the request came from', () => {
		const tabs = tabsWith(['https://e.com/a']);
		const opened = tabs.open({ ...emptyDraft(), url: 'https://e.com/s' }, { activate: false, savedAs: { collection: 'api', name: 'get-s' } })!;
		expect(tabs.active).not.toBe(opened);
		expect(opened.title).toBe('get-s');
	});

	it('refuses to open more than MAX_TABS', () => {
		const tabs = new TabsState();
		for (let i = 1; i < MAX_TABS; i++) expect(tabs.open()).not.toBeNull();
		expect(tabs.all).toHaveLength(MAX_TABS);
		expect(tabs.canOpen).toBe(false);
		expect(tabs.open()).toBeNull();
		expect(tabs.all).toHaveLength(MAX_TABS);
	});
});

describe('closing tabs', () => {
	it('shows the right neighbour when the shown tab closes, else the left', () => {
		const tabs = tabsWith(['a', 'b', 'c']);
		tabs.activate(tabs.all[1].id);
		tabs.close(tabs.all[1].id);
		expect(tabs.active.req.url).toBe('c');
		tabs.close(tabs.active.id);
		expect(tabs.active.req.url).toBe('a');
	});

	it('keeps the shown tab when another one closes', () => {
		const tabs = tabsWith(['a', 'b', 'c']);
		tabs.activate(tabs.all[2].id);
		tabs.close(tabs.all[0].id);
		expect(urls(tabs)).toEqual(['b', 'c']);
		expect(tabs.active.req.url).toBe('c');
	});

	it('closing the only tab leaves a blank one', () => {
		const tabs = tabsWith(['https://e.com/a']);
		const closed = tabs.close(tabs.active.id);
		expect(closed?.req.url).toBe('https://e.com/a');
		expect(tabs.all).toHaveLength(1);
		expect(tabs.active.req.url).toBe('');
		expect(tabs.close('missing')).toBeNull();
	});
});

describe('switching tabs', () => {
	it('goes to the Nth tab (9 = last) and ignores numbers without a tab', () => {
		const tabs = tabsWith(['a', 'b', 'c']);
		tabs.activateNumber(1);
		expect(tabs.active.req.url).toBe('a');
		tabs.activateNumber(3);
		expect(tabs.active.req.url).toBe('c');
		tabs.activateNumber(5);
		expect(tabs.active.req.url).toBe('c');
		tabs.activateNumber(1);
		tabs.activateNumber(9);
		expect(tabs.active.req.url).toBe('c');
	});

	it('cycles forward and back, wrapping around', () => {
		const tabs = tabsWith(['a', 'b', 'c']);
		tabs.activateNumber(3);
		tabs.cycle(1);
		expect(tabs.active.req.url).toBe('a');
		tabs.cycle(-1);
		expect(tabs.active.req.url).toBe('c');
	});

	it('ignores an unknown id', () => {
		const tabs = tabsWith(['a', 'b']);
		const before = tabs.active;
		tabs.activate('nope');
		expect(tabs.active).toBe(before);
	});
});

describe('editing and dirtiness per tab', () => {
	it('an edit makes only its own tab dirty', () => {
		const tabs = tabsWith(['a', 'b']);
		tabs.all[1].req.url = 'b-edited';
		expect(tabs.all.map((t) => t.isDirty)).toEqual([false, true]);
	});

	it('the shown tab follows the editor facade', async () => {
		const { request } = await import('./request.svelte');
		const { tabs: shared } = await import('./tabs.svelte');
		const second = shared.open({ ...emptyDraft(), url: 'https://e.com/second' })!;
		expect(request.url).toBe('https://e.com/second');
		request.url = 'https://e.com/second?x=1';
		expect(second.req.url).toBe('https://e.com/second?x=1');
		shared.activate(shared.all[0].id);
		expect(request.url).not.toBe('https://e.com/second?x=1');
		expect(typeof request.snapshot).toBe('function');
		expect(request.snapshot().url).toBe(shared.all[0].req.url);
		shared.close(second.id);
	});
});

describe('persisting and restoring', () => {
	it('snapshots every tab and restores them with their dirtiness, origin and the shown tab', () => {
		const tabs = tabsWith(['a', 'b', 'c']);
		tabs.all[1].req.url = 'b-edited';
		tabs.all[2].savedAs = { collection: 'api', name: 'get-c' };
		tabs.activateNumber(2);
		const stored = { tabs: tabs.snapshot(), active: tabs.activeIndex };
		expect(stored.tabs.map((t) => [t.draft.url, t.dirty])).toEqual([['a', false], ['b-edited', true], ['c', false]]);

		const restored = new TabsState();
		restored.restore(stored);
		expect(urls(restored)).toEqual(['a', 'b-edited', 'c']);
		expect(restored.active.req.url).toBe('b-edited');
		expect(restored.all.map((t) => t.isDirty)).toEqual([false, true, false]);
		expect(restored.all[2].title).toBe('get-c');
		// restored tabs are independent objects
		restored.all[0].req.url = 'changed';
		expect(tabs.all[0].req.url).toBe('a');
	});

	it('restoring nothing keeps the current tabs, and a bad active index is clamped', () => {
		const tabs = tabsWith(['a']);
		tabs.restore({ tabs: [], active: 0 });
		expect(urls(tabs)).toEqual(['a']);
		tabs.restore({ tabs: [{ draft: { ...emptyDraft(), url: 'x' }, dirty: false, savedAs: null }], active: 7 });
		expect(tabs.active.req.url).toBe('x');
	});
});
