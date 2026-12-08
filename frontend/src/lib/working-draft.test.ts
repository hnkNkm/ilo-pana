import { afterEach, describe, expect, it, vi } from 'vitest';
import { debounce } from './debounce';
import { emptyDraft, type RequestDraft } from './request-draft';
import { draftKey, draftIsDirty, loadWorkingDraft, saveWorkingDraft, WORKING_DRAFT_KEY } from './working-draft';

function storage(initial: Record<string, string> = {}) {
	const map = new Map(Object.entries(initial));
	return {
		getItem: (k: string) => map.get(k) ?? null,
		setItem: (k: string, v: string) => void map.set(k, v),
	};
}

function draft(over: Partial<RequestDraft> = {}): RequestDraft {
	return { ...emptyDraft(), url: 'https://e.com/x', ...over };
}

describe('draftIsDirty', () => {
	it('is clean only while the draft equals its baseline', () => {
		const d = draft();
		const baseline = draftKey(d);
		expect(draftIsDirty(baseline, d)).toBe(false);
		expect(draftIsDirty(baseline, draft({ url: 'https://e.com/y' }))).toBe(true);
		expect(draftIsDirty(baseline, draft({ body: 'x' }))).toBe(true);
	});

	it('a missing baseline always counts as dirty', () => {
		expect(draftIsDirty(null, draft())).toBe(true);
	});
});

describe('working draft persistence', () => {
	it('round-trips the draft and its dirty flag', () => {
		const s = storage();
		saveWorkingDraft(s, draft({ method: 'POST', body: '{}' }), true);
		const loaded = loadWorkingDraft(s);
		expect(loaded?.dirty).toBe(true);
		expect(loaded?.draft).toMatchObject({ method: 'POST', url: 'https://e.com/x', body: '{}' });
		saveWorkingDraft(s, draft(), false);
		expect(loadWorkingDraft(s)?.dirty).toBe(false);
	});

	it('masks sensitive header values and never stores auth secrets', () => {
		const s = storage();
		saveWorkingDraft(
			s,
			draft({
				headers: [
					{ key: 'Authorization', value: 'Bearer secret', enabled: true },
					{ key: 'Accept', value: 'a', enabled: true },
				],
				auth: { type: 'basic', username: 'al' },
			}),
			true
		);
		const raw = s.getItem(WORKING_DRAFT_KEY)!;
		expect(raw).not.toContain('secret');
		expect(loadWorkingDraft(s)?.draft.headers).toEqual([
			{ key: 'Authorization', value: '', enabled: true },
			{ key: 'Accept', value: 'a', enabled: true },
		]);
	});

	it('returns null for missing, corrupt or malformed storage', () => {
		expect(loadWorkingDraft(storage())).toBeNull();
		expect(loadWorkingDraft(undefined)).toBeNull();
		expect(loadWorkingDraft(storage({ [WORKING_DRAFT_KEY]: '{bad' }))).toBeNull();
		expect(loadWorkingDraft(storage({ [WORKING_DRAFT_KEY]: '42' }))).toBeNull();
		expect(loadWorkingDraft(storage({ [WORKING_DRAFT_KEY]: '{"dirty":true}' }))).toBeNull();
	});

	it('survives a failing storage', () => {
		const failing = {
			setItem: () => {
				throw new Error('denied');
			},
		};
		expect(() => saveWorkingDraft(failing, draft(), true)).not.toThrow();
	});
});

describe('debounce', () => {
	afterEach(() => vi.useRealTimers());

	it('runs once with the latest arguments after the delay', () => {
		vi.useFakeTimers();
		const fn = vi.fn();
		const d = debounce(fn, 500);
		d(1);
		vi.advanceTimersByTime(400);
		d(2);
		vi.advanceTimersByTime(400);
		expect(fn).not.toHaveBeenCalled();
		vi.advanceTimersByTime(100);
		expect(fn).toHaveBeenCalledTimes(1);
		expect(fn).toHaveBeenCalledWith(2);
	});

	it('flush runs the pending call immediately and only once', () => {
		vi.useFakeTimers();
		const fn = vi.fn();
		const d = debounce(fn, 500);
		d('a');
		d.flush();
		d.flush();
		vi.advanceTimersByTime(1000);
		expect(fn).toHaveBeenCalledTimes(1);
		expect(fn).toHaveBeenCalledWith('a');
	});

	it('cancel drops the pending call', () => {
		vi.useFakeTimers();
		const fn = vi.fn();
		const d = debounce(fn, 500);
		d('a');
		d.cancel();
		vi.advanceTimersByTime(1000);
		expect(fn).not.toHaveBeenCalled();
	});
});
