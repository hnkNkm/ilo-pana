// The single typed boundary to the Wails bindings. All DTO construction
// (models.ts) and binding calls ($wailsjs) happen here; components and App.svelte
// only deal with plain data. Regenerating the bindings touches this file alone.

import {
	AssertionKinds,
	CaptureSources,
	CancelRequest,
	DeleteCollection,
	DeleteEnvironment,
	DeleteRequest,
	ExecuteRequest,
	ExportCollection,
	ExportCollectionToFile,
	GenerateCurl,
	GetCollection,
	GetEnvironment,
	ImportCollection,
	ImportCurl,
	ImportOpenAPI,
	ListCollections,
	ListEnvironments,
	OpenImportFile,
	SaveEnvironment,
	SaveRequest,
	SaveResponseToFile,
	SensitiveHeaderRules,
} from '$wailsjs/go/main/App';
import { ClipboardGetText, ClipboardSetText, EventsOn } from '$wailsjs/runtime/runtime';
import type { CaptureSourceInfo } from './captures';
import { MENU_EVENT, parseMenuAction, type MenuAction } from './menu-actions';
import { assertion, capture, collection, config, curl, environment, response, service } from '$wailsjs/go/models';

export type ResponseData = response.ResponseData;
/** The response together with the outcome of the request's assertions. */
export type ExecuteResult = service.ExecuteResult;
export type Collection = collection.Collection;
export type SavedRequest = collection.SavedRequest;
export type Environment = environment.Environment;
export type AssertionRule = assertion.Rule;
export type AssertionResult = assertion.Result;
export type AssertionKindInfo = assertion.KindInfo;
export type CurlRequest = curl.Request;

export interface SendRequestInput {
	method: string;
	url: string;
	body: string;
	bodyFormat: 'raw' | 'form-data' | 'urlencoded';
	formFields: Array<{
		key: string;
		value: string;
		type: 'text' | 'file';
		fileName: string;
		/** Base64 of the file content (the backend decodes it into bytes). */
		fileContent: string;
		contentType: string;
	}>;
	headers: Record<string, string>;
	timeoutSec: number;
	sessionName: string;
	sessionNew: boolean;
	variables: Record<string, string>;
	environment: string;
	/** Skip TLS certificate verification. */
	insecure: boolean;
	/** Return the first redirect response instead of following it. */
	noFollow: boolean;
	/** Redirect limit (1..50) when following. */
	maxRedirects: number;
	/** Identifies the request so it can be cancelled with cancelRequest. */
	requestId?: string;
	/** Values to take from the response, reported with the result. */
	captures?: Array<{ variable: string; source: string; expression: string }>;
	/** Response assertions, evaluated by the backend in the same round trip. */
	assertions?: Array<{ name?: string; kind: string; target?: string; expected?: string }>;
}

type FormFieldInput = SendRequestInput['formFields'][number];

function toFormFields(fields: FormFieldInput[]): config.FormField[] {
	return fields
		.filter((f) => f.key.trim())
		.map(
			(f) =>
				new config.FormField({
					key: f.key.trim(),
					value: f.value,
					isFile: f.type === 'file',
					fileName: f.type === 'file' ? f.fileName : '',
					// Wails types []byte as number[], but Go's JSON decoder reads a base64 string.
					fileContent: (f.type === 'file' ? f.fileContent : '') as unknown as number[],
					contentType: f.contentType,
				})
		);
}

function toBackendBodyFormat(format: SendRequestInput['bodyFormat']): string {
	return format === 'raw' ? '' : format === 'form-data' ? 'multipart' : format;
}

/** Maps the editor's request input to the Wails DTO. */
export function toRequestParams(input: SendRequestInput): service.RequestParams {
	return new service.RequestParams({
		method: input.method,
		url: input.url,
		body: input.body,
		bodyFormat: toBackendBodyFormat(input.bodyFormat),
		formFields: toFormFields(input.formFields),
		headers: input.headers,
		timeoutMs: input.timeoutSec * 1000,
		sessionName: input.sessionName,
		sessionNew: input.sessionNew,
		variables: input.variables,
		environment: input.environment,
		insecure: input.insecure,
		noFollow: input.noFollow,
		maxRedirects: input.maxRedirects,
		requestId: input.requestId ?? '',
		assertions: (input.assertions ?? []).map((r) => newAssertionRule(r)),
		captures: (input.captures ?? []).map((r) => new capture.Rule(r)),
	});
}

export async function sendRequest(input: SendRequestInput): Promise<ExecuteResult> {
	return ExecuteRequest(toRequestParams(input));
}

/** Aborts the in-flight request started with this id; false when none was running. */
export async function cancelRequest(requestId: string): Promise<boolean> {
	return CancelRequest(requestId);
}

/** Builds an assertion rule DTO (used by the editor's rule rows). */
export function newAssertionRule(partial: { name?: string; kind: string; target?: string; expected?: string }): AssertionRule {
	return new assertion.Rule({ name: partial.name, kind: partial.kind, target: partial.target, expected: partial.expected });
}

/** Maps the editor's request input to the "Copy as cURL" DTO (variables are resolved by the backend). */
export function toCurlParams(input: SendRequestInput): service.CurlParams {
	return new service.CurlParams({
		method: input.method,
		url: input.url,
		headers: input.headers,
		body: input.body,
		bodyFormat: toBackendBodyFormat(input.bodyFormat),
		// The command only names files; their content is never needed here.
		formFields: toFormFields(input.formFields.map((f) => ({ ...f, fileContent: '' }))),
		environment: input.environment,
		variables: input.variables,
	});
}

/** Which header names carry secrets (the single list lives in Go). */
export async function sensitiveHeaderRules(): Promise<{ exact: string[]; suffixes: string[] }> {
	return SensitiveHeaderRules();
}

/** The assertion kinds the backend supports, with descriptions. */
export async function assertionKinds(): Promise<AssertionKindInfo[]> {
	return AssertionKinds();
}

/** The capture sources the backend supports (JSON path, header, status, body regex). */
export async function captureSources(): Promise<CaptureSourceInfo[]> {
	return CaptureSources();
}

export async function generateCurl(input: SendRequestInput): Promise<string> {
	return GenerateCurl(toCurlParams(input));
}

export async function importCurl(cmd: string): Promise<CurlRequest> {
	return ImportCurl(cmd);
}

export async function importOpenAPI(content: string, collectionName: string): Promise<number> {
	return ImportOpenAPI(content, collectionName);
}

/** Calls `handler` when an item of the native menu is chosen; returns the function that stops listening. Outside Wails it does nothing. */
export function onMenuAction(handler: (action: MenuAction) => void): () => void {
	if (typeof window === 'undefined' || typeof (window as { runtime?: { EventsOn?: unknown } }).runtime?.EventsOn !== 'function') {
		return () => {};
	}
	return EventsOn(MENU_EVENT, (payload: unknown) => {
		const action = parseMenuAction(payload);
		if (action) handler(action);
	});
}

// Clipboard (Wails runtime; the webview's navigator.clipboard is unreliable)

function hasRuntimeClipboard(): boolean {
	return typeof window !== 'undefined' && typeof (window as { runtime?: { ClipboardSetText?: unknown } }).runtime?.ClipboardSetText === 'function';
}

export async function readClipboard(): Promise<string> {
	// Without the Wails runtime (plain browser dev server) fall back to the web API.
	return hasRuntimeClipboard() ? ClipboardGetText() : navigator.clipboard.readText();
}

export async function writeClipboard(text: string): Promise<void> {
	if (!hasRuntimeClipboard()) {
		await navigator.clipboard.writeText(text);
		return;
	}
	if (!(await ClipboardSetText(text))) throw new Error('Could not write to the clipboard');
}

// Native file dialogs

export interface ImportedFile {
	name: string;
	content: string;
}

/** Asks where to save a response body; resolves to the chosen path, or '' when cancelled. */
/** Saves a response body; `isBase64` says `body` is the base64 of binary content. */
export async function saveResponseToFile(body: string, isBase64: boolean, suggestedName: string): Promise<string> {
	return SaveResponseToFile(body, isBase64, suggestedName);
}

/** Asks where to save a collection as JSON; resolves to the chosen path, or '' when cancelled. */
export async function exportCollectionToFile(name: string): Promise<string> {
	return ExportCollectionToFile(name);
}

/** Lets the user pick a file to import; resolves to null when cancelled. */
export async function openImportFile(kind: 'collection' | 'openapi' | 'curl'): Promise<ImportedFile | null> {
	return (await OpenImportFile(kind)) ?? null;
}

// Collections

export async function listCollections(): Promise<string[]> {
	return ListCollections();
}

export async function getCollection(name: string): Promise<Collection> {
	return GetCollection(name);
}

export async function saveRequest(collectionName: string, request: SavedRequest): Promise<void> {
	return SaveRequest(collectionName, request);
}

/** Wraps plain collection request data in the SavedRequest DTO. */
export function newSavedRequest(source: unknown): SavedRequest {
	return new collection.SavedRequest(source);
}

export async function deleteRequest(collectionName: string, requestName: string): Promise<void> {
	return DeleteRequest(collectionName, requestName);
}

export async function deleteCollection(name: string): Promise<void> {
	return DeleteCollection(name);
}

export async function exportCollection(name: string): Promise<string> {
	return ExportCollection(name);
}

export async function importCollection(json: string): Promise<void> {
	return ImportCollection(json);
}

// Environments

export async function listEnvironments(): Promise<string[]> {
	return ListEnvironments();
}

export async function getEnvironment(name: string): Promise<Environment> {
	return GetEnvironment(name);
}

export async function saveEnvironment(name: string, variables: Record<string, string>): Promise<void> {
	return SaveEnvironment(name, variables);
}

export async function deleteEnvironment(name: string): Promise<void> {
	return DeleteEnvironment(name);
}
