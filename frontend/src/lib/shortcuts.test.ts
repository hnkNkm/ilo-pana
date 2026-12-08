import { describe, expect, it } from 'vitest';
import { isFindShortcut, isMacPlatform, isTypingTarget, matchShortcut, shortcutLabel, SHORTCUTS, type KeyInfo } from './shortcuts';

function key(key: string, over: Partial<KeyInfo> = {}): KeyInfo {
	return { key, metaKey: false, ctrlKey: false, altKey: false, shiftKey: false, isComposing: false, typing: false, ...over };
}

describe('matchShortcut', () => {
	it('Cmd or Ctrl + Enter sends, even while typing', () => {
		expect(matchShortcut(key('Enter', { metaKey: true, typing: true }))).toBe('send');
		expect(matchShortcut(key('Enter', { ctrlKey: true }))).toBe('send');
		expect(matchShortcut(key('Enter'))).toBeNull();
	});

	it('Cmd/Ctrl + S saves and + L focuses the URL (case-insensitive)', () => {
		expect(matchShortcut(key('s', { metaKey: true }))).toBe('save');
		expect(matchShortcut(key('S', { ctrlKey: true }))).toBe('save');
		expect(matchShortcut(key('l', { ctrlKey: true }))).toBe('focusUrl');
		expect(matchShortcut(key('s'))).toBeNull();
	});

	it('does not claim Shift/Alt variants of the editing shortcuts', () => {
		expect(matchShortcut(key('s', { metaKey: true, shiftKey: true }))).toBeNull();
		expect(matchShortcut(key('s', { metaKey: true, altKey: true }))).toBeNull();
		expect(matchShortcut(key('Enter', { metaKey: true, altKey: true }))).toBeNull();
	});

	it('"?" opens help only when not typing; Cmd/Ctrl + / always does', () => {
		expect(matchShortcut(key('?', { shiftKey: true }))).toBe('help');
		expect(matchShortcut(key('?', { shiftKey: true, typing: true }))).toBeNull();
		expect(matchShortcut(key('/', { metaKey: true, typing: true }))).toBe('help');
		expect(matchShortcut(key('/', { ctrlKey: true }))).toBe('help');
		expect(matchShortcut(key('?', { ctrlKey: true }))).toBeNull();
	});

	it('Escape cancels, but not as part of a chord', () => {
		expect(matchShortcut(key('Escape', { typing: true }))).toBe('cancel');
		expect(matchShortcut(key('Escape', { metaKey: true }))).toBeNull();
		expect(matchShortcut(key('Escape', { shiftKey: true }))).toBeNull();
	});

	it('ignores keys during IME composition', () => {
		expect(matchShortcut(key('Enter', { metaKey: true, isComposing: true }))).toBeNull();
	});
});

describe('isTypingTarget', () => {
	it('treats text controls as typing and buttons/checkboxes as not', () => {
		expect(isTypingTarget({ tagName: 'INPUT', type: 'text' })).toBe(true);
		expect(isTypingTarget({ tagName: 'input', type: 'url' })).toBe(true);
		expect(isTypingTarget({ tagName: 'INPUT' })).toBe(true);
		expect(isTypingTarget({ tagName: 'TEXTAREA' })).toBe(true);
		expect(isTypingTarget({ tagName: 'DIV', isContentEditable: true })).toBe(true);
		expect(isTypingTarget({ tagName: 'INPUT', type: 'checkbox' })).toBe(false);
		expect(isTypingTarget({ tagName: 'BUTTON' })).toBe(false);
		expect(isTypingTarget(null)).toBe(false);
	});
});

describe('labels and platform', () => {
	it('shows platform-specific labels', () => {
		expect(shortcutLabel('send', true)).toBe('⌘⏎');
		expect(shortcutLabel('send', false)).toBe('Ctrl+Enter');
		expect(SHORTCUTS.map((s) => s.id)).toEqual(['send', 'sendFromUrl', 'cancel', 'save', 'focusUrl', 'find', 'help']);
	});

	it('detects macOS', () => {
		expect(isMacPlatform('MacIntel', '')).toBe(true);
		expect(isMacPlatform('', 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)')).toBe(true);
		expect(isMacPlatform('Win32', 'Mozilla/5.0 (Windows NT 10.0)')).toBe(false);
		expect(isMacPlatform('Linux x86_64', 'X11')).toBe(false);
	});
});

describe('isFindShortcut', () => {
	it('is Cmd/Ctrl+F only', () => {
		expect(isFindShortcut(key('f', { metaKey: true }))).toBe(true);
		expect(isFindShortcut(key('F', { ctrlKey: true }))).toBe(true);
		expect(isFindShortcut(key('f'))).toBe(false);
		expect(isFindShortcut(key('f', { metaKey: true, shiftKey: true }))).toBe(false);
		expect(isFindShortcut(key('f', { metaKey: true, altKey: true }))).toBe(false);
		expect(isFindShortcut(key('f', { metaKey: true, isComposing: true }))).toBe(false);
		expect(matchShortcut(key('f', { metaKey: true }))).toBeNull(); // not an app-wide shortcut
	});
});
