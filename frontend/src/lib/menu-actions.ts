// The native application menu (macOS) tells the page what was chosen through
// the "menu:action" runtime event; see menu.go.

export const MENU_EVENT = 'menu:action';

export type MenuAction = 'new-tab' | 'close-tab' | 'save-request' | 'keyboard-shortcuts';

const ACTIONS: readonly string[] = ['new-tab', 'close-tab', 'save-request', 'keyboard-shortcuts'];

/** The action an event payload names, or null for anything else. */
export function parseMenuAction(payload: unknown): MenuAction | null {
	return typeof payload === 'string' && ACTIONS.includes(payload) ? (payload as MenuAction) : null;
}
