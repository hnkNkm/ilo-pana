// Application-level GUI state as a runes class: the last result, the loading
// flag, history, collections, environments and status messages, plus the
// actions that coordinate them with the request editor state.

import {
	deleteCollection,
	deleteRequest,
	evaluateAssertions,
	exportCollection,
	generateCurl,
	getCollection,
	listCollections,
	listEnvironments,
	newAssertionRule,
	sendRequest,
	type AssertionResult,
	type Collection,
	type SavedRequest,
} from '../app-client';
import { extractErrorMessage } from '../format';
import {
	addHistoryEntry,
	clearHistory,
	loadHistory,
	saveHistory,
	type HistoryEntry,
	type HistoryOutcome,
} from '../history';
import {
	importCollectionJson,
	importCurlCommand,
	importOpenApiDocument,
	saveDraftToCollection,
} from '../importers';
import { fromSavedRequest, type RequestDraft } from '../request-draft';
import { applyError, NO_RESULT, responseResult, type LastResult } from '../response-state';
import { request, type RequestState } from './request.svelte';

const storage = typeof localStorage === 'undefined' ? null : localStorage;

export class AppState {
	lastResult = $state<LastResult>(NO_RESULT);
	isLoading = $state(false);
	history = $state<HistoryEntry[]>(loadHistory(storage));
	historyUrls = $derived([...new Set(this.history.map((h) => h.url))]);
	environments = $state<string[]>([]);
	collections = $state<Collection[]>([]);
	collectionError = $state('');
	collectionMessage = $state('');

	private readonly req: RequestState;

	constructor(req: RequestState) {
		this.req = req;
	}

	// ---- Result --------------------------------------------------------------

	setError(message: string) {
		this.lastResult = applyError(this.lastResult, message);
	}

	// ---- Sending -------------------------------------------------------------

	async send() {
		const req = this.req;
		if (this.isLoading || !req.url.trim() || req.blockedReason) return;
		// Capture everything now: the user may keep editing while the request runs.
		const draft = req.snapshot();
		const input = req.toRequestInput();
		const rules = req.assertionRules.map((r) => newAssertionRule(r));
		const startedAt = performance.now();
		let outcome: HistoryOutcome = { status: 'error', elapsedMs: 0 };
		this.isLoading = true;
		this.setError('');

		try {
			const result = await sendRequest(input);
			outcome = { status: result.statusCode, elapsedMs: result.elapsedMs };

			// Run configured assertions against the response
			req.assertionError = '';
			let results: AssertionResult[] = [];
			if (rules.length) {
				try {
					results = await evaluateAssertions(result, rules);
				} catch (e) {
					results = [];
					req.assertionError = extractErrorMessage(e);
				}
			}
			this.lastResult = responseResult(result, results);
		} catch (err) {
			outcome = { status: 'error', elapsedMs: Math.round(performance.now() - startedAt) };
			this.setError(extractErrorMessage(err));
		} finally {
			// "New session" resets the stored session, so it applies to one send only.
			req.sessionNew = false;
			this.isLoading = false;
		}
		this.recordHistory(draft, outcome);
	}

	async copyAsCurl() {
		const req = this.req;
		this.setError('');
		try {
			const cmd = await generateCurl(req.method, req.url, req.requestHeaders, req.sentPayload.body);
			await navigator.clipboard.writeText(cmd);
			this.setError('');
		} catch (e) {
			this.setError(extractErrorMessage(e));
		}
	}

	// ---- History -------------------------------------------------------------

	/** Records the request exactly as it was when Send was pressed, whether or not a response arrived. */
	private recordHistory(draft: RequestDraft, outcome: HistoryOutcome) {
		this.history = addHistoryEntry(this.history, draft, Date.now(), outcome);
		saveHistory(this.history, storage);
	}

	restoreHistory(entry: HistoryEntry) {
		this.req.apply(entry);
		this.lastResult = NO_RESULT;
	}

	clearHistory() {
		this.history = [];
		clearHistory(storage);
	}

	// ---- Environments --------------------------------------------------------

	async refreshEnvironments() {
		try {
			const names = await listEnvironments();
			this.environments = names;
			if (this.req.environment && !names.includes(this.req.environment)) {
				this.req.environment = '';
			}
		} catch {
			// environments just won't load
		}
	}

	// ---- Collections ---------------------------------------------------------

	setCollectionStatus(error: string, message: string) {
		this.collectionError = error;
		this.collectionMessage = message;
	}

	async refreshCollections() {
		try {
			const names = await listCollections();
			const loaded: Collection[] = [];
			for (const name of names) {
				try {
					loaded.push(await getCollection(name));
				} catch {
					// skip unreadable collection
				}
			}
			this.collections = loaded;
		} catch (e) {
			this.collectionError = extractErrorMessage(e);
		}
	}

	/** Runs a collection action, reporting its message or error; `refresh` reloads the collection list on success. */
	private async runCollectionAction(action: () => Promise<string | void>, refresh = false) {
		this.setCollectionStatus('', '');
		try {
			const message = await action();
			if (message) this.setCollectionStatus('', message);
			if (refresh) void this.refreshCollections();
		} catch (e) {
			this.setCollectionStatus(extractErrorMessage(e), '');
		}
	}

	loadSavedRequest(req: SavedRequest) {
		this.req.apply(fromSavedRequest(req));
		this.lastResult = NO_RESULT;
		this.setCollectionStatus('', '');
	}

	saveCurrentRequest(collectionName: string, requestName: string) {
		return this.runCollectionAction(
			() => saveDraftToCollection(collectionName, requestName, this.req.snapshot()),
			true
		);
	}

	importCollectionFromClipboard() {
		return this.runCollectionAction(async () => importCollectionJson(await navigator.clipboard.readText()), true);
	}

	importCurlFromClipboard() {
		return this.runCollectionAction(async () => {
			const { draft, message } = await importCurlCommand(await navigator.clipboard.readText());
			this.req.apply(draft);
			return message;
		});
	}

	importOpenApi(file: File, collectionName: string) {
		return this.runCollectionAction(async () => importOpenApiDocument(await file.text(), collectionName), true);
	}

	removeSavedRequest(c: Collection, req: SavedRequest) {
		return this.runCollectionAction(async () => {
			await deleteRequest(c.name, req.name);
			if (c.requests.length === 1) {
				await this.refreshCollections();
			} else {
				const fresh = await getCollection(c.name);
				const idx = this.collections.findIndex((s) => s.name === c.name);
				if (idx >= 0) this.collections[idx] = fresh;
			}
		});
	}

	removeCollection(c: Collection) {
		return this.runCollectionAction(async () => {
			await deleteCollection(c.name);
			await this.refreshCollections();
		});
	}

	exportCollection(c: Collection) {
		return this.runCollectionAction(async () => {
			await navigator.clipboard.writeText(await exportCollection(c.name));
			return `Exported "${c.name}" to clipboard.`;
		});
	}
}

export const app = new AppState(request);
