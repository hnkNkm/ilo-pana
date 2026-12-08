import { describe, expect, it } from 'vitest';
import { parseMenuAction } from './menu-actions';

describe('parseMenuAction', () => {
	it('accepts the actions the menu sends', () => {
		for (const action of ['new-tab', 'close-tab', 'save-request', 'keyboard-shortcuts']) {
			expect(parseMenuAction(action)).toBe(action);
		}
	});

	it('ignores anything else', () => {
		for (const bad of ['', 'quit', 'New Tab', null, undefined, 3, {}, ['new-tab']]) {
			expect(parseMenuAction(bad), String(bad)).toBeNull();
		}
	});
});
