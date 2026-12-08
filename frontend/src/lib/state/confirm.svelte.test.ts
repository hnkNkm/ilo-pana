import { describe, expect, it } from 'vitest';
import { ConfirmState } from './confirm.svelte';

const opts = { title: 't', description: 'd', confirmLabel: 'Go' };

describe('ConfirmState', () => {
	it('resolves true on confirm and clears the pending question', async () => {
		const c = new ConfirmState();
		const answer = c.ask(opts);
		expect(c.pending).toMatchObject({ title: 't', confirmLabel: 'Go' });
		c.settle(true);
		expect(await answer).toBe(true);
		expect(c.pending).toBeNull();
	});

	it('resolves false on cancel', async () => {
		const c = new ConfirmState();
		const answer = c.ask(opts);
		c.settle(false);
		expect(await answer).toBe(false);
	});

	it('a new question cancels the one still open', async () => {
		const c = new ConfirmState();
		const first = c.ask(opts);
		const second = c.ask({ ...opts, title: 'second' });
		expect(await first).toBe(false);
		expect(c.pending?.title).toBe('second');
		c.settle(true);
		expect(await second).toBe(true);
	});

	it('settling with nothing pending is harmless', () => {
		expect(() => new ConfirmState().settle(true)).not.toThrow();
	});
});
