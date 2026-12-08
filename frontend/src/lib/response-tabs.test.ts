import { describe, expect, it } from 'vitest';
import { activeResponseTab, availableResponseTabs } from './response-tabs';

describe('availableResponseTabs', () => {
	it('lists Captures only when the result has capture outcomes', () => {
		expect(availableResponseTabs(0)).not.toContain('captures');
		expect(availableResponseTabs(2)).toContain('captures');
	});

	it('keeps the remaining tabs in display order', () => {
		expect(availableResponseTabs(1)).toEqual(['body', 'headers', 'cookies', 'timing', 'request', 'captures', 'assertions']);
	});
});

describe('activeResponseTab', () => {
	it('keeps an available selection', () => {
		expect(activeResponseTab('headers', 0)).toBe('headers');
		expect(activeResponseTab('captures', 3)).toBe('captures');
		expect(activeResponseTab('assertions', 0)).toBe('assertions');
	});

	it('falls back to Body when Captures disappears with the next result', () => {
		expect(activeResponseTab('captures', 0)).toBe('body');
	});

	it('falls back to Body for an unknown selection', () => {
		expect(activeResponseTab('nope', 2)).toBe('body');
	});
});
