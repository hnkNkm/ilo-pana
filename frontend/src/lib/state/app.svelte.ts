// Application-level GUI state as a runes class: the last result, the loading
// flag, history, collections, environments and status messages, plus the
// actions that coordinate them with the request editor state.

import {
	assertionKinds,
	captureSources,
	saveEnvironment,
	sensitiveHeaderRules,
	cancelRequest,
	exportCollectionToFile,
	openImportFile,
	readClipboard,
	saveResponseToFile,
	writeClipboard,
	deleteCollection,
	deleteRequest,
	exportCollection,
	generateCurl,
	getCollection,
	getEnvironment,
	listCollections,
	listEnvironments,
	sendRequest,
	type Collection,
	type SavedRequest,
} from '../app-client';
import type { KindInfo } from '../assertion-kinds';
import {
	capturedValues,
	captureTarget,
	captureToast,
	describeTarget,
	mergeIntoEnvironment,
	mergeIntoRows,
	type CaptureResultInfo,
	type CaptureSourceInfo,
	type CaptureTarget,
} from '../captures';
import { extractErrorMessage, isCancelledError } from '../format';
import {
	addHistoryEntry,
	clearHistory,
	loadHistory,
	removeHistoryEntry,
	saveHistory,
	type HistoryEntry,
	type HistoryOutcome,
} from '../history';
import { detectImportKind, MAX_IMPORT_BYTES, type ImportKind } from '../import-detect';
import {
	importCollectionJson,
	importCurlCommand,
	importOpenApiDocument,
	saveDraftToCollection,
} from '../importers';
import { collectionNameFromJson, wouldOverwriteRequest, wouldReplaceCollection } from '../collection-rules';
import { notify } from '../notify';
import { MAX_TABS } from '../tabs-persistence';
import { setSensitiveRules } from '../sensitive-headers';
import { mergeVariables, rowsToVariableMap, type VariableMap } from '../variables';
import { newKeyValueRow } from '../rows';
import { fromSavedRequest, type RequestDraft } from '../request-draft';
import { draftHasBody } from '../request-rules';
import { applyError, CANCELLED_RESULT, NO_RESULT, responseResult, type LastResult } from '../response-state';
import { confirm } from './confirm.svelte';
import type { RequestState } from './request-state.svelte';
import type { RequestTab } from './tab.svelte';
import { tabs as defaultTabs, type TabsState } from './tabs.svelte';
import { ui } from './ui.svelte';

const CANCELLED = Symbol('cancelled');

const storage = typeof localStorage === 'undefined' ? null : localStorage;

export class AppState {
	/** The open request tabs; every send, load and save acts on the active one unless a tab is named. */
	readonly tabs: TabsState;
	history = $state<HistoryEntry[]>(loadHistory(storage));
	historyUrls = $derived([...new Set(this.history.map((h) => h.url))]);
	/** Variables of the selected environment (for the resolved-URL preview, tooltips and completion). */
	environmentVariables = $state<VariableMap>({});
	private environmentLoad = 0;

	/** Every variable a request would see: the environment's, overridden by the request's own enabled ones. */
	get variables(): VariableMap {
		return mergeVariables(this.environmentVariables, rowsToVariableMap(this.req.variables));
	}

	get variableNames(): string[] {
		return Object.keys(this.variables);
	}
	environments = $state<string[]>([]);
	/** Assertion kinds from the backend; the Assertions tab is driven by this list. */
	assertionKinds = $state<KindInfo[]>([]);
	/** The capture sources the backend supports. */
	captureSources = $state<CaptureSourceInfo[]>([]);
	private sendSeq = 0;
	collections = $state<Collection[]>([]);

	constructor(tabs: TabsState) {
		this.tabs = tabs;
	}

	// ---- The active tab ------------------------------------------------------

	/** The shown tab. */
	get tab(): RequestTab {
		return this.tabs.active;
	}

	/** The editor state of the shown tab. */
	private get req(): RequestState {
		return this.tabs.active.req;
	}

	get lastResult(): LastResult {
		return this.tab.lastResult;
	}

	get isLoading(): boolean {
		return this.tab.isLoading;
	}

	/** The collection request the shown tab was loaded from or last saved as, to prefill the Save dialog. */
	get savedAs(): RequestTab['savedAs'] {
		return this.tab.savedAs;
	}

	// ---- Result --------------------------------------------------------------

	private setError(tab: RequestTab, message: string) {
		tab.lastResult = applyError(tab.lastResult, message);
	}

	// ---- Sending -------------------------------------------------------------

	/** Sends the shown tab's request. */
	send(): Promise<void> {
		return this.sendTab(this.tab);
	}

	/**
	 * Sends a tab's request. Everything it needs (editor state, result,
	 * cancellation) belongs to the tab, so another tab can be shown, edited
	 * or sent meanwhile without the two mixing.
	 */
	private async sendTab(tab: RequestTab) {
		const req = tab.req;
		if (tab.isLoading || !req.url.trim() || req.blockedReason) return;
		// Capture everything now: the user may keep editing while the request runs.
		const draft = req.snapshot();
		const requestId = crypto.randomUUID();
		const input = { ...req.toRequestInput(), requestId };
		const startedAt = performance.now();
		const elapsed = () => Math.round(performance.now() - startedAt);
		let outcome: HistoryOutcome = { status: 'error', elapsedMs: 0 };
		let captured: CaptureResultInfo[] = [];
		const sendId = ++this.sendSeq;
		const cancelled = new Promise<typeof CANCELLED>((resolve) => {
			tab.signalCancel = () => resolve(CANCELLED);
		});
		tab.activeRequestId = requestId;
		tab.isLoading = true;
		this.setError(tab, '');

		try {
			const sent = sendRequest(input);
			const result = await Promise.race([sent, cancelled]);
			if (result === CANCELLED) {
				// Do not wait for the backend to wind down; ignore how it ends.
				sent.catch(() => {});
				outcome = { status: 'cancelled', elapsedMs: elapsed() };
				tab.lastResult = CANCELLED_RESULT;
			} else {
				// The backend evaluated the assertions in the same round trip.
				const data = result.response;
				if (!data) throw new Error('the backend returned no response');
				outcome = { status: data.statusCode, elapsedMs: data.elapsedMs };
				captured = result.captures ?? [];
				tab.lastResult = responseResult(data, result.assertions ?? [], captured);
				tab.shownSend = sendId;
			}
		} catch (err) {
			if (isCancelledError(err)) {
				outcome = { status: 'cancelled', elapsedMs: elapsed() };
				tab.lastResult = CANCELLED_RESULT;
			} else {
				outcome = { status: 'error', elapsedMs: elapsed() };
				this.setError(tab, extractErrorMessage(err));
			}
		} finally {
			// "New session" resets the stored session, so it applies to one send only.
			req.sessionNew = false;
			tab.isLoading = false;
			tab.activeRequestId = null;
			tab.signalCancel = null;
		}
		this.recordHistory(draft, outcome);
		// The request is now in history, so edits made before Send are not at risk.
		req.markClean(draft);
		const target = await this.applyCaptures(req, captured);
		if (target && tab.shownSend === sendId && tab.lastResult.kind === 'response') {
			tab.lastResult = { ...tab.lastResult, capturedTo: target };
		}
	}

	/** Aborts the shown tab's request in flight. */
	cancel() {
		this.cancelTab(this.tab);
	}

	/** Aborts a tab's request in flight; the UI leaves the loading state at once. */
	cancelTab(tab: RequestTab) {
		const id = tab.activeRequestId;
		const signal = tab.signalCancel;
		if (!tab.isLoading || id === null || signal === null) return;
		tab.signalCancel = null;
		signal();
		// The backend registers the request just after Send; retry once if the
		// cancel raced ahead of it.
		void (async () => {
			try {
				if (!(await cancelRequest(id))) {
					await new Promise((resolve) => setTimeout(resolve, 100));
					await cancelRequest(id);
				}
			} catch {
				// the UI already left the loading state; nothing else to do
			}
		})();
	}

	async copyAsCurl() {
		const req = this.req;
		try {
			const cmd = await generateCurl(req.toRequestInput());
			await writeClipboard(cmd);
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
		this.tab.savedAs = null;
		this.req.apply(draft);
		this.req.markClean();
		this.tab.lastResult = NO_RESULT;
		// A restored request that carries a body opens on the Body tab.
		if (draftHasBody(draft)) ui.requestTab = 'body';
	}

	// ---- Tabs ----------------------------------------------------------------

	/** Opens a blank tab and shows it. */
	newTab() {
		if (!this.tabs.open()) this.tellTabLimit();
	}

	private openInNewTab(draft: RequestDraft, savedAs: RequestTab['savedAs']) {
		if (!this.tabs.open(draft, { savedAs })) {
			this.tellTabLimit();
			return;
		}
		// A request that carries a body opens on the Body tab.
		if (draftHasBody(draft)) ui.requestTab = 'body';
	}

	private tellTabLimit() {
		notify.warning(`At most ${MAX_TABS} tabs can be open. Close one first.`);
	}

	/** Closes a tab, asking first when it has edits that were not sent or saved; its request in flight is cancelled. */
	async closeTab(id: string) {
		const tab = this.tabs.all.find((t) => t.id === id);
		if (!tab) return;
		if (tab.isDirty) {
			const close = await confirm.ask({
				title: 'Close tab with unsaved changes?',
				description: `"${tab.title}" has edits that were not sent or saved. Closing it discards them.`,
				confirmLabel: 'Close tab',
				destructive: true,
			});
			if (!close) return;
		}
		this.cancelTab(tab);
		this.tabs.close(id);
	}

	closeActiveTab() {
		return this.closeTab(this.tabs.active.id);
	}

	// ---- History -------------------------------------------------------------

	/** Records the request exactly as it was when Send was pressed, whether or not a response arrived. */
	private recordHistory(draft: RequestDraft, outcome: HistoryOutcome) {
		this.history = addHistoryEntry(this.history, draft, Date.now(), outcome);
		saveHistory(this.history, storage);
	}

	/** Restores a history entry into the shown tab, or into a new one (`inNewTab`). */
	async restoreHistory(entry: HistoryEntry, inNewTab = false) {
		if (inNewTab) {
			this.openInNewTab(entry, null);
			return;
		}
		if (!(await this.confirmDiscard())) return;
		this.load(entry);
	}

	/** Removes one request from the history. */
	deleteHistoryEntry(entry: HistoryEntry) {
		this.history = removeHistoryEntry(this.history, entry);
		saveHistory(this.history, storage);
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

	/** Aligns header masking with the backend's definition of sensitive headers. */
	async refreshSensitiveHeaders() {
		try {
			setSensitiveRules(await sensitiveHeaderRules());
		} catch {
			// the built-in defaults mirror the backend list
		}
	}

	async refreshAssertionKinds() {
		try {
			this.assertionKinds = await assertionKinds();
		} catch (e) {
			notify.error(`Could not load assertion kinds: ${extractErrorMessage(e)}`);
		}
	}

	async refreshCaptureSources() {
		try {
			this.captureSources = await captureSources();
		} catch (e) {
			notify.error(`Could not load capture sources: ${extractErrorMessage(e)}`);
		}
	}

	/**
	 * Writes the values a response captured into the environment the request
	 * used (saved to disk) or, with none selected, into the request's own
	 * variables. Returns where they went, or null when nothing was written.
	 */
	private async applyCaptures(req: RequestState, results: CaptureResultInfo[]): Promise<CaptureTarget | null> {
		const values = capturedValues(results);
		const names = Object.keys(values);
		if (names.length === 0) return null;
		const target = captureTarget(req.environment);
		try {
			if (target.kind === 'environment') {
				const env = await getEnvironment(target.name);
				await saveEnvironment(target.name, mergeIntoEnvironment({ ...(env.variables ?? {}) }, values));
				if (req === this.req) await this.syncEnvironmentVariables();
			} else {
				req.variables = mergeIntoRows(req.variables, values, (key, value) => newKeyValueRow(key, value));
			}
			notify.success(captureToast(names, target));
			return target;
		} catch (e) {
			notify.error(`Could not store the captured values in ${describeTarget(target)}: ${extractErrorMessage(e)}`);
			return null;
		}
	}

	// ---- Environments --------------------------------------------------------

	async refreshEnvironments() {
		try {
			const names = await listEnvironments();
			this.environments = names;
			for (const tab of this.tabs.all) {
				if (tab.req.environment && !names.includes(tab.req.environment)) tab.req.environment = '';
			}
		} catch {
			// environments just won't load
		}
		await this.syncEnvironmentVariables();
	}

	/** Loads the selected environment's variables (cleared when none is selected or it cannot be read). */
	async syncEnvironmentVariables() {
		const name = this.req.environment;
		const load = ++this.environmentLoad;
		let loaded: VariableMap = {};
		if (name) {
			try {
				loaded = { ...((await getEnvironment(name)).variables ?? {}) };
			} catch {
				loaded = {};
			}
		}
		// a newer selection or refresh may have started meanwhile
		if (load === this.environmentLoad) this.environmentVariables = loaded;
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

	async loadSavedRequest(req: SavedRequest, collectionName?: string, inNewTab = false) {
		if (inNewTab) {
			this.openInNewTab(fromSavedRequest(req), collectionName ? { collection: collectionName, name: req.name } : null);
			return;
		}
		if (!(await this.confirmDiscard())) return;
		this.load(fromSavedRequest(req));
		if (collectionName) this.tab.savedAs = { collection: collectionName, name: req.name };
	}

	/**
	 * Saves the shown request. Replacing an existing one needs a confirmation, unless the caller
	 * already got it (`overwriteConfirmed`: the Save dialog's submit button reads "Overwrite").
	 */
	saveCurrentRequest(collectionName: string, requestName: string, { overwriteConfirmed = false } = {}): Promise<boolean> {
		return this.runCollectionAction(async () => {
			if (!overwriteConfirmed && wouldOverwriteRequest(this.collections, collectionName, requestName)) {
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
			this.tab.savedAs = { collection: collectionName.trim(), name: requestName.trim() };
			return message;
		}, true);
	}

	// ---- Imports (clipboard, file dialog, drag and drop) --------------------

	/** Imports text of one kind. Resolves to the success message, or false when the user declined. */
	private async importAction(kind: ImportKind, content: string): Promise<string | false> {
		if (kind === 'collection') {
			const name = collectionNameFromJson(content);
			if (wouldReplaceCollection(this.collections, name)) {
				const replace = await confirm.ask({
					title: 'Replace existing collection?',
					description: `A collection named "${name}" already exists. Importing replaces it and all of its requests.`,
					confirmLabel: 'Replace',
					destructive: true,
				});
				if (!replace) return false;
			}
			const message = await importCollectionJson(content);
			void this.refreshCollections();
			return message;
		}
		if (kind === 'openapi') {
			const message = await importOpenApiDocument(content, '');
			void this.refreshCollections();
			return message;
		}
		const { draft, message, warnings } = await importCurlCommand(content);
		if (!(await this.confirmDiscard())) return false;
		this.load(draft);
		if (warnings.length > 0) notify.warning(`${warnings.length === 1 ? 'Note' : 'Notes'}: ${warnings.join(' · ')}`);
		return message;
	}

	/** Reads text from `source` (null = cancelled) and imports it as `kind`. */
	private runImport(kind: ImportKind, source: () => Promise<string | null>) {
		return this.runCollectionAction(async () => {
			const content = await source();
			if (content === null) return false;
			return this.importAction(kind, content);
		});
	}

	importFromClipboard(kind: 'collection' | 'curl') {
		return this.runImport(kind, () => readClipboard());
	}

	importFromFile(kind: ImportKind) {
		return this.runImport(kind, async () => (await openImportFile(kind))?.content ?? null);
	}

	/** Imports a file dropped on the window; its type is detected from name and content. */
	importDroppedFile(file: File) {
		return this.runCollectionAction(async () => {
			if (file.size > MAX_IMPORT_BYTES) throw new Error(`${file.name} is too large to import`);
			const content = await file.text();
			const kind = detectImportKind(file.name, content);
			if (!kind) throw new Error(`${file.name} is not a collection, OpenAPI spec or cURL command`);
			return this.importAction(kind, content);
		});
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
			await writeClipboard(await exportCollection(c.name));
			return `Exported "${c.name}" to clipboard.`;
		});
	}

	exportCollectionToFile(c: Collection) {
		return this.runCollectionAction(async () => {
			const path = await exportCollectionToFile(c.name);
			return path ? `Exported "${c.name}" to ${path}.` : false;
		});
	}

	/** Saves a response body through the native save dialog (`isBase64`: the body is binary, base64-encoded). */
	async saveResponse(body: string, isBase64: boolean, suggestedName: string): Promise<void> {
		try {
			const path = await saveResponseToFile(body, isBase64, suggestedName);
			if (path) notify.success(`Saved response to ${path}`);
		} catch (e) {
			notify.error(extractErrorMessage(e));
		}
	}
}

export const app = new AppState(defaultTabs);
