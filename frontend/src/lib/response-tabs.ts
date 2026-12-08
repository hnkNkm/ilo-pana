// Which sub-tab of the response pane is shown. The Captures trigger exists only
// when the result carries capture outcomes, so a stored selection can go stale
// between requests; the pane always resolves it against the current result.

export type ResponseTab = 'body' | 'headers' | 'cookies' | 'timing' | 'request' | 'captures' | 'assertions';

export const DEFAULT_RESPONSE_TAB: ResponseTab = 'body';

/** The tabs rendered for a result with `captureCount` capture outcomes. */
export function availableResponseTabs(captureCount: number): ResponseTab[] {
	const tabs: ResponseTab[] = ['body', 'headers', 'cookies', 'timing', 'request'];
	if (captureCount > 0) tabs.push('captures');
	tabs.push('assertions');
	return tabs;
}

/** The selected tab when it is available for this result, else Body. */
export function activeResponseTab(selected: string, captureCount: number): ResponseTab {
	const tabs = availableResponseTabs(captureCount);
	return tabs.find((t) => t === selected) ?? DEFAULT_RESPONSE_TAB;
}
