// Keyboard shortcut rules. Pure: components pass in a plain description of the
// key event and act on the returned id.

export type ShortcutId = 'send' | 'save' | 'focusUrl' | 'help' | 'cancel';

/** Shortcuts handled inside a pane rather than app-wide. */
export type PaneShortcutId = 'find';
export type TabShortcutId = 'newTab' | 'closeTab' | 'switchTab' | 'nextTab';

export interface KeyInfo {
	key: string;
	metaKey: boolean;
	ctrlKey: boolean;
	altKey: boolean;
	shiftKey: boolean;
	/** True during IME composition (Enter then confirms text, it must not trigger actions). */
	isComposing: boolean;
	/** True when focus is in a control that takes text input. */
	typing: boolean;
}

export interface ShortcutInfo {
	id: ShortcutId | PaneShortcutId | TabShortcutId | 'sendFromUrl';
	description: string;
	/** Display strings per platform. */
	mac: string;
	other: string;
}

export const SHORTCUTS: readonly ShortcutInfo[] = [
	{ id: 'send', description: 'Send the request', mac: '⌘⏎', other: 'Ctrl+Enter' },
	{ id: 'sendFromUrl', description: 'Send the request (from the URL field)', mac: '⏎', other: 'Enter' },
	{ id: 'cancel', description: 'Cancel the request in flight', mac: 'Esc', other: 'Esc' },
	{ id: 'save', description: 'Save the request to a collection', mac: '⌘S', other: 'Ctrl+S' },
	{ id: 'focusUrl', description: 'Focus the URL field', mac: '⌘L', other: 'Ctrl+L' },
	{ id: 'newTab', description: 'New request tab', mac: '⌘T', other: 'Ctrl+T' },
	{ id: 'closeTab', description: 'Close the tab (Delete on a focused tab too)', mac: '⌘W', other: 'Ctrl+W' },
	{ id: 'switchTab', description: 'Go to tab 1–8 (9: the last tab)', mac: '⌘1…⌘9', other: 'Ctrl+1…Ctrl+9' },
	{ id: 'nextTab', description: 'Next / previous tab', mac: '⌃Tab / ⌃⇧Tab', other: 'Ctrl+Tab / Ctrl+Shift+Tab' },
	{ id: 'find', description: 'Search the response body (with the response pane focused)', mac: '⌘F', other: 'Ctrl+F' },
	{ id: 'help', description: 'Show keyboard shortcuts', mac: '? or ⌘/', other: '? or Ctrl+/' },
];

export function shortcutLabel(id: ShortcutInfo['id'], isMac: boolean): string {
	const info = SHORTCUTS.find((s) => s.id === id);
	if (!info) return '';
	return isMac ? info.mac : info.other;
}

export function isMacPlatform(platform: string, userAgent: string): boolean {
	return /mac|iphone|ipad|ipod/i.test(platform) || /mac os|iphone|ipad/i.test(userAgent);
}

const NON_TEXT_INPUT_TYPES = new Set(['checkbox', 'radio', 'button', 'submit', 'reset', 'file', 'range', 'color', 'image']);

/** Whether typing characters into this element should not be treated as shortcuts. */
export function isTypingTarget(target: { tagName?: string; type?: string; isContentEditable?: boolean } | null | undefined): boolean {
	if (!target) return false;
	if (target.isContentEditable) return true;
	const tag = (target.tagName ?? '').toUpperCase();
	if (tag === 'TEXTAREA' || tag === 'SELECT') return true;
	if (tag === 'INPUT') return !NON_TEXT_INPUT_TYPES.has((target.type ?? 'text').toLowerCase());
	return false;
}

/**
 * Maps a key event to an app shortcut. Cmd and Ctrl are interchangeable;
 * the plain "?" shortcut only applies when the user is not typing.
 */
export function matchShortcut(e: KeyInfo): ShortcutId | null {
	if (e.isComposing) return null;
	if (e.key === 'Escape' && !e.metaKey && !e.ctrlKey && !e.altKey && !e.shiftKey) return 'cancel';
	const mod = e.metaKey || e.ctrlKey;
	const key = e.key.toLowerCase();
	if (mod && !e.altKey) {
		if (key === 'enter') return 'send';
		if (!e.shiftKey) {
			if (key === 's') return 'save';
			if (key === 'l') return 'focusUrl';
			if (key === '/') return 'help';
		}
		return null;
	}
	if (!mod && !e.altKey && e.key === '?' && !e.typing) return 'help';
	return null;
}

/** Cmd/Ctrl+F, for the response pane's search. */
export function isFindShortcut(e: Pick<KeyInfo, 'key' | 'metaKey' | 'ctrlKey' | 'altKey' | 'shiftKey' | 'isComposing'>): boolean {
	return !e.isComposing && (e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'f';
}

export type TabShortcut =
	| { kind: 'new' }
	| { kind: 'close' }
	| { kind: 'next' }
	| { kind: 'prev' }
	/** 1-based: 1..8 the Nth tab, 9 the last. */
	| { kind: 'number'; n: number };

/**
 * Tab shortcuts: Cmd/Ctrl+T new, Cmd/Ctrl+W close, Cmd/Ctrl+1..9 go to a tab,
 * Ctrl+Tab / Ctrl+Shift+Tab (also Ctrl+PageDown / PageUp) next and previous.
 */
export function matchTabShortcut(e: KeyInfo): TabShortcut | null {
	if (e.isComposing || e.altKey) return null;
	if (e.ctrlKey && !e.metaKey) {
		if (e.key === 'Tab') return { kind: e.shiftKey ? 'prev' : 'next' };
		if (!e.shiftKey && e.key === 'PageDown') return { kind: 'next' };
		if (!e.shiftKey && e.key === 'PageUp') return { kind: 'prev' };
	}
	if (!(e.metaKey || e.ctrlKey) || e.shiftKey) return null;
	const key = e.key.toLowerCase();
	if (key === 't') return { kind: 'new' };
	if (key === 'w') return { kind: 'close' };
	if (/^[1-9]$/.test(key)) return { kind: 'number', n: Number(key) };
	return null;
}
