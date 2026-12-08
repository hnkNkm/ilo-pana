// `request` is the editor state of the active request tab. Components import
// it like a plain object (request.url, bind:value={request.timeoutSec}) and
// follow the tab the user switches to; each tab owns its own RequestState.

import { tabs } from './tabs.svelte';
import type { RequestState } from './request-state.svelte';

export { RequestState, type CaptureRow } from './request-state.svelte';

/** Forwards every read, write and method call to the active tab's RequestState. */
export const request: RequestState = new Proxy({} as RequestState, {
	get(_, key) {
		const target = tabs.active.req;
		const value = Reflect.get(target, key, target);
		// methods must run on the real instance (its private state is not reachable through the proxy)
		return typeof value === 'function' ? value.bind(target) : value;
	},
	set(_, key, value) {
		const target = tabs.active.req;
		return Reflect.set(target, key, value, target);
	},
	has(_, key) {
		return key in tabs.active.req;
	},
});
