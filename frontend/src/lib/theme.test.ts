import { describe, expect, it } from 'vitest';
import { parseThemePreference, resolveTheme } from './theme';

describe('parseThemePreference', () => {
	it('accepts explicit choices and treats everything else as system', () => {
		expect(parseThemePreference('light')).toBe('light');
		expect(parseThemePreference('dark')).toBe('dark');
		expect(parseThemePreference('system')).toBe('system');
		expect(parseThemePreference(null)).toBe('system');
		expect(parseThemePreference(undefined)).toBe('system');
		expect(parseThemePreference('purple')).toBe('system');
	});
});

describe('resolveTheme', () => {
	it('follows the system only in system mode', () => {
		expect(resolveTheme('system', true)).toBe('dark');
		expect(resolveTheme('system', false)).toBe('light');
		expect(resolveTheme('dark', false)).toBe('dark');
		expect(resolveTheme('light', true)).toBe('light');
	});
});
