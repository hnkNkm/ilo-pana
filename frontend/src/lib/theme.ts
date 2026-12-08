// Theme preference rules. No DOM dependencies; the DOM side lives in
// state/ui.svelte.ts and (before first paint) in the inline script of
// index.html, which must apply the same rule as resolveTheme().

export type ThemePreference = 'light' | 'dark' | 'system';
export type ResolvedTheme = 'light' | 'dark';

export const THEME_KEY = 'ilo-pana-theme';

/** Anything other than an explicit light/dark choice means "follow the system". */
export function parseThemePreference(raw: string | null | undefined): ThemePreference {
	return raw === 'light' || raw === 'dark' ? raw : 'system';
}

export function resolveTheme(preference: ThemePreference, systemPrefersDark: boolean): ResolvedTheme {
	if (preference === 'system') return systemPrefersDark ? 'dark' : 'light';
	return preference;
}
