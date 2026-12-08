// One request tab: its own editor state, last result and request in flight.
// A request keeps running in its tab while another tab is shown.

import { NO_RESULT, type LastResult } from '../response-state';
import { tabTitle } from '../tab-model';
import type { SavedOrigin } from '../tabs-persistence';
import { RequestState } from './request-state.svelte';

export class RequestTab {
	readonly id = crypto.randomUUID();
	readonly req: RequestState;
	lastResult = $state<LastResult>(NO_RESULT);
	isLoading = $state(false);
	/** The collection request this tab was loaded from or last saved as. */
	savedAs = $state<SavedOrigin | null>(null);

	/** Id of the request in flight (the backend can cancel it by this id). */
	activeRequestId: string | null = null;
	signalCancel: (() => void) | null = null;
	/** Which send produced `lastResult` (see AppState.send). */
	shownSend = 0;

	constructor(req: RequestState = new RequestState()) {
		this.req = req;
	}

	get title(): string {
		return tabTitle(this.savedAs?.name, this.req.method, this.req.url);
	}

	get isDirty(): boolean {
		return this.req.isDirty;
	}
}
