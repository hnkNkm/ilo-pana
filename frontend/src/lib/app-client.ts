// The single typed boundary to the Wails bindings. All DTO construction
// (models.ts) and binding calls ($wailsjs) happen here; components and App.svelte
// only deal with plain data. Regenerating the bindings touches this file alone.

import {
	CancelRequest,
	DeleteCollection,
	DeleteEnvironment,
	DeleteRequest,
	EvaluateAssertions,
	ExecuteRequest,
	ExportCollection,
	GenerateCurl,
	GetCollection,
	GetEnvironment,
	ImportCollection,
	ImportCurl,
	ImportOpenAPI,
	ListCollections,
	ListEnvironments,
	SaveEnvironment,
	SaveRequest,
} from '$wailsjs/go/main/App';
import { assertion, collection, config, curl, environment, response, service } from '$wailsjs/go/models';

export type ResponseData = response.ResponseData;
export type Collection = collection.Collection;
export type SavedRequest = collection.SavedRequest;
export type Environment = environment.Environment;
export type AssertionRule = assertion.Rule;
export type AssertionResult = assertion.Result;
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
		fileContent: number[];
		contentType: string;
	}>;
	headers: Record<string, string>;
	timeoutSec: number;
	sessionName: string;
	sessionNew: boolean;
	variables: Record<string, string>;
	environment: string;
	/** Identifies the request so it can be cancelled with cancelRequest. */
	requestId?: string;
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
					fileContent: f.type === 'file' ? f.fileContent : [],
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
		requestId: input.requestId ?? '',
	});
}

export async function sendRequest(input: SendRequestInput): Promise<ResponseData> {
	return ExecuteRequest(toRequestParams(input));
}

/** Aborts the in-flight request started with this id; false when none was running. */
export async function cancelRequest(requestId: string): Promise<boolean> {
	return CancelRequest(requestId);
}

export async function evaluateAssertions(result: ResponseData, rules: AssertionRule[]): Promise<AssertionResult[]> {
	return EvaluateAssertions(result, rules);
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
		formFields: toFormFields(input.formFields),
		environment: input.environment,
		variables: input.variables,
	});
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
