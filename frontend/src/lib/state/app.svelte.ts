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
import { collectionNameFromJson, wouldOverwriteRequest, wouldReplaceCollection } from '../collection-rules';
import { notify } from '../notify';
import { fromSavedRequest, type RequestDraft } from '../request-draft';
import { draftHasBody } from '../request-rules';
import { applyError, NO_RESULT, responseResult, type LastResult } from '../response-state';
import { confirm } from './confirm.svelte';
import { request, type RequestState } from './request.svelte';
import { ui } from './ui.svelte';

const storage = typeof localStorage === 'undefined' ? null : localStorage;

export class AppState {
	lastResult = $state<LastResult>(NO_RESULT);
	isLoading = $state(false);
	history = $state<HistoryEntry[]>(loadHistory(storage));
	historyUrls = $derived([...new Set(this.history.map((h) => h.url))]);
	environments = $state<string[]>([]);
	collections = $state<Collection[]>([]);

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
		// The request is now in history, so edits made before Send are not at risk.
		req.markClean(draft);
	}

	async copyAsCurl() {
		const req = this.req;
		try {
			const cmd = await generateCurl(req.toRequestInput());
			await navigator.clipboard.writeText(cmd);
			notify.success('cURL command copied to clipboard');
		} catch (e) {
			notify.error(extractErrorMessage(e));
		}
	}

	// ---- Loading requests into the editor -----------------------------------

	/** True when loading another request may proceed (editor is clean or the user accepts losing edits). */
	private async confirmDiscard(): Promise<boolean> {
		if (!this.req.isDirty) return true;
		return confirm.ask({
			title: 'Discard unsaved changes?',
			description: 'The request in the editor has edits that were not sent or saved. Loading another request replaces them.',
			confirmLabel: 'Discard changes',
			destructive: true,
		});
	}

	private load(draft: RequestDraft) {
		this.req.apply(draft);
		this.req.markClean();
		this.lastResult = NO_RESULT;
		// A restored request that carries a body opens on the Body tab.
		if (draftHasBody(draft)) ui.requestTab = 'body';
	}

	// ---- History -------------------------------------------------------------

	/** Records the request exactly as it was when Send was pressed, whether or not a response arrived. */
	private recordHistory(draft: RequestDraft, outcome: HistoryOutcome) {
		this.history = addHistoryEntry(this.history, draft, Date.now(), outcome);
		saveHistory(this.history, storage);
	}

	async restoreHistory(entry: HistoryEntry) {
		if (!(await this.confirmDiscard())) return;
		this.load(entry);
	}

	async clearHistory() {
		const confirmed = await confirm.ask({
			title: 'Clear history?',
			description: 'All recorded requests are removed. This cannot be undone.',
			confirmLabel: 'Clear history',
			destructive: true,
		});
		if (!confirmed) return;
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
			notify.error(extractErrorMessage(e));
		}
	}

	/**
	 * Runs a collection action and reports the outcome as a toast. The action
	 * returns its success message, or `false` when the user cancelled.
	 * `refresh` reloads the collection list after success. Resolves true on success.
	 */
	private async runCollectionAction(action: () => Promise<string | void | false>, refresh = false): Promise<boolean> {
		try {
			const result = await action();
			if (result === false) return false;
			if (result) notify.success(result);
			if (refresh) void this.refreshCollections();
			return true;
		} catch (e) {
			notify.error(extractErrorMessage(e));
			return false;
		}
	}

	async loadSavedRequest(req: SavedRequest) {
		if (!(await this.confirmDiscard())) return;
		this.load(fromSavedRequest(req));
	}

	saveCurrentRequest(collectionName: string, requestName: string): Promise<boolean> {
		return this.runCollectionAction(async () => {
			if (wouldOverwriteRequest(this.collections, collectionName, requestName)) {
				const overwrite = await confirm.ask({
					title: 'Overwrite saved request?',
					description: `"${collectionName.trim()}" already has a request named "${requestName.trim()}". Saving replaces it.`,
					confirmLabel: 'Overwrite',
					destructive: true,
				});
				if (!overwrite) return false;
			}
			const draft = this.req.snapshot();
			const message = await saveDraftToCollection(collectionName, requestName, draft);
			this.req.markClean(draft);
			return message;
		}, true);
	}

	importCollectionFromClipboard() {
		return this.runCollectionAction(async () => {
			const json = await navigator.clipboard.readText();
			const name = collectionNameFromJson(json);
			if (wouldReplaceCollection(this.collections, name)) {
				const replace = await confirm.ask({
					title: 'Replace existing collection?',
					description: `A collection named "${name}" already exists. Importing replaces it and all of its requests.`,
					confirmLabel: 'Replace',
					destructive: true,
				});
				if (!replace) return false;
			}
			return importCollectionJson(json);
		}, true);
	}

	importCurlFromClipboard() {
		return this.runCollectionAction(async () => {
			const { draft, message, warnings } = await importCurlCommand(await navigator.clipboard.readText());
			if (!(await this.confirmDiscard())) return false;
			this.load(draft);
			if (warnings.length > 0) notify.warning(`${warnings.length === 1 ? 'Note' : 'Notes'}: ${warnings.join(' · ')}`);
			return message;
		});
	}

	importOpenApi(file: File, collectionName: string) {
		return this.runCollectionAction(async () => importOpenApiDocument(await file.text(), collectionName), true);
	}

	removeSavedRequest(c: Collection, req: SavedRequest) {
		return this.runCollectionAction(async () => {
			const confirmed = await confirm.ask({
				title: 'Delete saved request?',
				description: `"${req.name}" will be removed from "${c.name}". This cannot be undone.`,
				confirmLabel: 'Delete',
				destructive: true,
			});
			if (!confirmed) return false;
			await deleteRequest(c.name, req.name);
			if (c.requests.length === 1) {
				await this.refreshCollections();
			} else {
				const fresh = await getCollection(c.name);
				const idx = this.collections.findIndex((s) => s.name === c.name);
				if (idx >= 0) this.collections[idx] = fresh;
			}
			return `Deleted "${req.name}".`;
		});
	}

	removeCollection(c: Collection) {
		return this.runCollectionAction(async () => {
			const confirmed = await confirm.ask({
				title: 'Delete collection?',
				description: `"${c.name}" and its ${c.requests.length} saved request${c.requests.length === 1 ? '' : 's'} will be removed. This cannot be undone.`,
				confirmLabel: 'Delete collection',
				destructive: true,
			});
			if (!confirmed) return false;
			await deleteCollection(c.name);
			await this.refreshCollections();
			return `Deleted collection "${c.name}".`;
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
