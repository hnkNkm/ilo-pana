// Presentation state: theme and layout. Persisted in localStorage.

import { isMacPlatform } from '../shortcuts';
import { parseRatio } from '../split';
import { parseThemePreference, resolveTheme, THEME_KEY, type ResolvedTheme, type ThemePreference } from '../theme';

const SIDEBAR_KEY = 'ilo-pana-sidebar-open';
const SPLIT_KEY = 'ilo-pana-split-ratio';

const storage = typeof localStorage === 'undefined' ? null : localStorage;

function read(key: string): string | null {
	try {
		return storage?.getItem(key) ?? null;
	} catch {
		return null;
	}
}

function write(key: string, value: string) {
	try {
		storage?.setItem(key, value);
	} catch {
		// storage unavailable: the choice just won't persist
	}
}

export class UiState {
	theme = $state<ThemePreference>(parseThemePreference(read(THEME_KEY)));
	systemPrefersDark = $state(false);
	resolvedTheme = $derived<ResolvedTheme>(resolveTheme(this.theme, this.systemPrefersDark));
	sidebarOpen = $state(read(SIDEBAR_KEY) !== 'false');
	/** Share of the main area's height taken by the request pane. */
	splitRatio = $state(parseRatio(read(SPLIT_KEY)));
	saveDialogOpen = $state(false);
	shortcutsOpen = $state(false);
	/** A file is being dragged over the window. */
	dragging = $state(false);
	/** Active request editor tab (params, headers, auth, variables, assertions, body). */
	requestTab = $state('params');
	isMac = typeof navigator !== 'undefined' && isMacPlatform(navigator.platform ?? '', navigator.userAgent ?? '');
	environmentDialogOpen = $state(false);
	/** Environment loaded into the editor dialog ('' = a new one). */
	environmentEditTarget = $state('');

	setTheme(theme: ThemePreference) {
		this.theme = theme;
		write(THEME_KEY, theme);
		this.applyTheme();
	}

	openEnvironmentEditor(name: string) {
		this.environmentEditTarget = name;
		this.environmentDialogOpen = true;
	}

	setSplitRatio(ratio: number) {
		this.splitRatio = ratio;
		write(SPLIT_KEY, String(ratio));
	}

	toggleSidebar() {
		this.sidebarOpen = !this.sidebarOpen;
		write(SIDEBAR_KEY, String(this.sidebarOpen));
	}

	private applyTheme() {
		document.documentElement.classList.toggle('dark', this.resolvedTheme === 'dark');
	}

	/** Starts following prefers-color-scheme; returns the cleanup function. */
	init(): () => void {
		const query = window.matchMedia('(prefers-color-scheme: dark)');
		this.systemPrefersDark = query.matches;
		this.applyTheme();
		const onChange = (e: MediaQueryListEvent) => {
			this.systemPrefersDark = e.matches;
			this.applyTheme();
		};
		query.addEventListener('change', onChange);
		return () => query.removeEventListener('change', onChange);
	}
}

export const ui = new UiState();
