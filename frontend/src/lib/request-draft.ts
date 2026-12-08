// Request draft: a versioned, serializable snapshot of the request editor
// state. History entries, saved collections and imported requests all
// serialize/restore through this module.
//
// What each store keeps:
//   - History (automatic, localStorage) and collections (explicit save, on
//     disk) both keep the whole draft: method, URL, headers, body, body
//     format, form fields (file name and content type only), variables,
//     timeout, session name, environment, assertions and the auth type and
//     username.
//   - Never persisted anywhere: auth passwords/tokens and file contents
//     (restored requests ask for them again), and "new session".
//
// Secrets policy:
//   - History (automatic, localStorage): sensitive header values
//     (see sensitive-headers.ts, aligned with Go's internal/sensitive) are
//     blanked before serialization.
//   - Collections: headers are kept as-is because saving them is
//     intentional.

import { inferRawType, type RawType } from './body-types';
import type { DraftCapture } from './captures';
import { clampMaxRedirects, clampTimeoutSec, MAX_REDIRECTS_DEFAULT } from './request-rules';
import { isSensitiveHeader } from './sensitive-headers';

// Version 2 added `auth`, version 3 the transport options, version 4 the
// enabled flag of headers and variables and the raw body type, version 5 the
// capture rules. Older entries load with defaults (the raw type is inferred
// from Content-Type and body);
// deserializeDraft always returns the current version.
// `sessionNew` is deliberately not part of a draft: "new session" resets the
// stored session, so it must never be replayed from history or collections.
export const DRAFT_VERSION = 5;

export type DraftBodyFormat = 'raw' | 'form-data' | 'urlencoded';

export interface DraftHeader {
	key: string;
	value: string;
	/** Disabled rows are kept but not sent. */
	enabled: boolean;
}

export interface DraftVariable {
	key: string;
	value: string;
	enabled: boolean;
}

export interface DraftFormField {
	key: string;
	value: string;
	type: 'text' | 'file';
	fileName: string;
	contentType: string;
	/** True when a file was attached. The content itself is never persisted. */
	hasFile: boolean;
}

export interface DraftAssertion {
	name: string;
	kind: string;
	target: string;
	expected: string;
}

export type DraftAuthType = 'none' | 'basic' | 'bearer';

export interface DraftAuth {
	type: DraftAuthType;
	username: string;
}

/** Per-request connection options. */
export interface DraftTransport {
	/** True skips TLS certificate verification (the "Verify TLS" option off). */
	insecure: boolean;
	followRedirects: boolean;
	/** Redirect limit while following, 1..50. */
	maxRedirects: number;
}

export interface RequestDraft {
	version: typeof DRAFT_VERSION;
	method: string;
	url: string;
	headers: DraftHeader[];
	body: string;
	bodyFormat: DraftBodyFormat;
	/** What a raw body is (JSON, text, ...), or 'none' for no body; only used while bodyFormat is 'raw'. */
	rawType: RawType;
	formFields: DraftFormField[];
	variables: DraftVariable[];
	timeoutSec: number;
	sessionName: string;
	/** Auth type and username only; passwords and tokens are never persisted. */
	auth: DraftAuth;
	environment: string;
	assertions: DraftAssertion[];
	/** Values taken from the response into variables (request chaining). */
	captures: DraftCapture[];
	transport: DraftTransport;
}

/** Returns a copy of headers with sensitive values blanked out. */
export function maskSensitiveHeaders(headers: DraftHeader[]): DraftHeader[] {
	return headers.map((h) => (isSensitiveHeader(h.key) ? { ...h, value: '' } : h));
}

/** Verified TLS, redirects followed up to the default limit. */
export function defaultTransport(): DraftTransport {
	return { insecure: false, followRedirects: true, maxRedirects: MAX_REDIRECTS_DEFAULT };
}

/** A blank draft with defaults matching a fresh editor state. */
export function emptyDraft(): RequestDraft {
	return {
		version: DRAFT_VERSION,
		method: 'GET',
		url: '',
		headers: [],
		body: '',
		bodyFormat: 'raw',
		rawType: 'json',
		formFields: [],
		variables: [],
		timeoutSec: 30,
		sessionName: '',
		auth: { type: 'none', username: '' },
		environment: '',
		assertions: [],
		captures: [],
		transport: defaultTransport(),
	};
}

/** Serializes a draft to JSON for storage. */
export function serializeDraft(draft: RequestDraft): string {
	return JSON.stringify(draft);
}

/**
 * Parses a stored draft. Legacy entries (pre-versioning, e.g. old history
 * items that only carried method/url/headers/body) are filled with defaults
 * so previously persisted data keeps loading. Returns null for invalid input.
 */
export function deserializeDraft(raw: string): RequestDraft | null {
	let data: unknown;
	try {
		data = JSON.parse(raw);
	} catch {
		return null;
	}
	return draftFromUnknown(data);
}

/** Like deserializeDraft for an already-parsed value (e.g. one element of a stored array). */
export function draftFromUnknown(data: unknown): RequestDraft | null {
	if (typeof data !== 'object' || data === null) return null;
	const src = data as Record<string, unknown>;
	const draft = emptyDraft();
	if (typeof src.method === 'string') draft.method = src.method;
	if (typeof src.url === 'string') draft.url = src.url;
	if (typeof src.body === 'string') draft.body = src.body;
	if (src.bodyFormat === 'raw' || src.bodyFormat === 'form-data' || src.bodyFormat === 'urlencoded') {
		draft.bodyFormat = src.bodyFormat;
	}
	if (typeof src.timeoutSec === 'number') draft.timeoutSec = clampTimeoutSec(src.timeoutSec);
	if (typeof src.sessionName === 'string') draft.sessionName = src.sessionName;
	if (typeof src.auth === 'object' && src.auth !== null) {
		const auth = src.auth as Record<string, unknown>;
		if (auth.type === 'basic' || auth.type === 'bearer') {
			draft.auth = { type: auth.type, username: auth.type === 'basic' && typeof auth.username === 'string' ? auth.username : '' };
		}
	}
	if (typeof src.transport === 'object' && src.transport !== null) {
		const t = src.transport as Record<string, unknown>;
		draft.transport = {
			insecure: t.insecure === true,
			followRedirects: t.followRedirects !== false,
			maxRedirects: typeof t.maxRedirects === 'number' ? clampMaxRedirects(t.maxRedirects) : MAX_REDIRECTS_DEFAULT,
		};
	}
	if (typeof src.environment === 'string') draft.environment = src.environment;
	if (Array.isArray(src.headers)) {
		draft.headers = (src.headers as unknown[])
			.filter((h) => typeof h === 'object' && h !== null)
			.map((h) => {
				const row = h as Record<string, unknown>;
				return { key: typeof row.key === 'string' ? row.key : '', value: typeof row.value === 'string' ? row.value : '', enabled: row.enabled !== false };
			});
	}
	if (Array.isArray(src.formFields)) {
		draft.formFields = (src.formFields as unknown[])
			.filter((f) => typeof f === 'object' && f !== null)
			.map((f) => {
				const row = f as Record<string, unknown>;
				return {
					key: typeof row.key === 'string' ? row.key : '',
					value: typeof row.value === 'string' ? row.value : '',
					type: row.type === 'file' ? 'file' : 'text',
					fileName: typeof row.fileName === 'string' ? row.fileName : '',
					contentType: typeof row.contentType === 'string' ? row.contentType : '',
					hasFile: row.hasFile === true || row.type === 'file',
				};
			});
	}
	if (Array.isArray(src.variables)) {
		draft.variables = (src.variables as unknown[])
			.filter((v) => typeof v === 'object' && v !== null)
			.map((v) => {
				const row = v as Record<string, unknown>;
				return { key: typeof row.key === 'string' ? row.key : '', value: typeof row.value === 'string' ? row.value : '', enabled: row.enabled !== false };
			});
	}
	if (Array.isArray(src.assertions)) {
		draft.assertions = (src.assertions as unknown[])
			.filter((a) => typeof a === 'object' && a !== null)
			.map((a) => {
				const row = a as Record<string, unknown>;
				return {
					name: typeof row.name === 'string' ? row.name : '',
					kind: typeof row.kind === 'string' ? row.kind : '',
					target: typeof row.target === 'string' ? row.target : '',
					expected: typeof row.expected === 'string' ? row.expected : '',
				};
			});
	}
	if (Array.isArray(src.captures)) {
		draft.captures = (src.captures as unknown[])
			.filter((c) => typeof c === 'object' && c !== null)
			.map((c) => {
				const row = c as Record<string, unknown>;
				return {
					variable: typeof row.variable === 'string' ? row.variable : '',
					source: typeof row.source === 'string' ? row.source : 'json_path',
					expression: typeof row.expression === 'string' ? row.expression : '',
				};
			});
	}
	draft.rawType = isRawType(src.rawType) ? src.rawType : inferRawType(draft.headers, draft.body);
	return draft;
}

function isRawType(v: unknown): v is RawType {
	return v === 'none' || v === 'json' || v === 'text' || v === 'xml' || v === 'html';
}

/** Shape of a collection entry (matches Go collection.SavedRequest). */
export interface SavedRequestLike {
	name?: string;
	method: string;
	url: string;
	headers?: Record<string, string>;
	/** Header rows switched off in the editor: kept, not sent. */
	disabledHeaders?: Record<string, string>;
	body?: string;
	variables?: Record<string, string>;
	disabledVariables?: Record<string, string>;
	/** "multipart" or "urlencoded"; absent for a raw body. */
	bodyFormat?: string;
	formFields?: Array<{ key: string; value?: string; type?: string; fileName?: string; contentType?: string }>;
	timeoutSec?: number;
	sessionName?: string;
	environment?: string;
	assertions?: Array<{ name?: string; kind: string; target?: string; expected?: string }>;
	auth?: { type: string; username?: string };
	captures?: Array<{ variable: string; source: string; expression?: string }>;
	insecure?: boolean;
	noFollow?: boolean;
	/** 0 or absent = the default limit. */
	maxRedirects?: number;
}

/** Builds a draft from a collection entry, filling defaults for gaps (older entries lack the newer fields). */
export function fromSavedRequest(req: SavedRequestLike): RequestDraft {
	const draft = emptyDraft();
	draft.method = req.method;
	draft.url = req.url;
	draft.body = req.body ?? '';
	if (req.headers) {
		draft.headers = Object.entries(req.headers).map(([key, value]) => ({ key, value, enabled: true }));
	}
	if (req.disabledHeaders) {
		draft.headers.push(...Object.entries(req.disabledHeaders).map(([key, value]) => ({ key, value, enabled: false })));
	}
	if (req.variables) {
		draft.variables = Object.entries(req.variables).map(([key, value]) => ({ key, value, enabled: true }));
	}
	if (req.disabledVariables) {
		draft.variables.push(...Object.entries(req.disabledVariables).map(([key, value]) => ({ key, value, enabled: false })));
	}
	if (req.bodyFormat === 'multipart' || req.bodyFormat === 'urlencoded') {
		draft.bodyFormat = req.bodyFormat === 'multipart' ? 'form-data' : 'urlencoded';
	}
	if (req.formFields) {
		draft.formFields = req.formFields.map((f) => ({
			key: f.key,
			value: f.value ?? '',
			type: f.type === 'file' ? 'file' : 'text',
			fileName: f.fileName ?? '',
			contentType: f.contentType ?? '',
			hasFile: f.type === 'file',
		}));
	}
	if (typeof req.timeoutSec === 'number' && req.timeoutSec > 0) draft.timeoutSec = clampTimeoutSec(req.timeoutSec);
	draft.sessionName = req.sessionName ?? '';
	draft.environment = req.environment ?? '';
	if (req.assertions) {
		draft.assertions = req.assertions.map((a) => ({
			name: a.name ?? '',
			kind: a.kind,
			target: a.target ?? '',
			expected: a.expected ?? '',
		}));
	}
	if (req.captures) {
		draft.captures = req.captures.map((c) => ({ variable: c.variable, source: c.source, expression: c.expression ?? '' }));
	}
	draft.transport = {
		insecure: req.insecure === true,
		followRedirects: req.noFollow !== true,
		maxRedirects: req.maxRedirects ? clampMaxRedirects(req.maxRedirects) : MAX_REDIRECTS_DEFAULT,
	};
	if (req.auth && (req.auth.type === 'basic' || req.auth.type === 'bearer')) {
		draft.auth = { type: req.auth.type, username: req.auth.type === 'basic' ? (req.auth.username ?? '') : '' };
	}
	draft.rawType = inferRawType(draft.headers, draft.body);
	return draft;
}

/** What curl import returns: a request plus form data and notes about ignored options. */
export interface CurlRequestLike {
	method: string;
	url: string;
	headers?: Record<string, string>;
	body?: string;
	/** "", "multipart" or "urlencoded". */
	bodyFormat?: string;
	formFields?: Array<{ key: string; value?: string; isFile?: boolean; fileName?: string; contentType?: string }>;
	warnings?: string[];
}

/**
 * Builds a draft from an imported curl command. Form data becomes form
 * fields; file parts carry no content, so the editor asks for them to be
 * re-attached.
 */
export function fromCurlRequest(req: CurlRequestLike): RequestDraft {
	const draft = fromSavedRequest({ method: req.method, url: req.url, headers: req.headers, body: req.body });
	if (req.bodyFormat === 'multipart' || req.bodyFormat === 'urlencoded') {
		draft.bodyFormat = req.bodyFormat === 'multipart' ? 'form-data' : 'urlencoded';
		draft.formFields = (req.formFields ?? []).map((f) => ({
			key: f.key,
			value: f.value ?? '',
			type: f.isFile ? 'file' : 'text',
			fileName: f.fileName ?? '',
			contentType: f.contentType ?? '',
			hasFile: f.isFile === true,
		}));
	}
	return draft;
}

/** Splits rows into the enabled and the disabled ones as name -> value maps (blank names dropped, the last duplicate wins). */
function splitRows(rows: ReadonlyArray<{ key: string; value: string; enabled: boolean }>): [Record<string, string>, Record<string, string>] {
	const enabled: Record<string, string> = {};
	const disabled: Record<string, string> = {};
	for (const row of rows) {
		const key = row.key.trim();
		if (key) (row.enabled ? enabled : disabled)[key] = row.value;
	}
	return [enabled, disabled];
}

/** Maps a draft to the subset a collection entry stores. */
export function toSavedRequest(name: string, draft: RequestDraft): SavedRequestLike {
	const [headers, disabledHeaders] = splitRows(draft.headers);
	const [variables, disabledVariables] = splitRows(draft.variables);
	const saved: SavedRequestLike = {
		name,
		method: draft.method,
		url: draft.url,
		headers,
		// "None" means no body: nothing of an earlier body is saved either
		body: draft.bodyFormat === 'raw' && draft.rawType === 'none' ? '' : draft.body,
		variables,
		timeoutSec: draft.timeoutSec,
		sessionName: draft.sessionName,
		environment: draft.environment,
	};
	if (Object.keys(disabledHeaders).length > 0) saved.disabledHeaders = disabledHeaders;
	if (Object.keys(disabledVariables).length > 0) saved.disabledVariables = disabledVariables;
	if (draft.bodyFormat !== 'raw') {
		saved.bodyFormat = draft.bodyFormat === 'form-data' ? 'multipart' : 'urlencoded';
		// File contents are never saved, only the name and type to re-attach.
		saved.formFields = draft.formFields
			.filter((f) => f.key.trim())
			.map((f) =>
				f.type === 'file'
					? { key: f.key.trim(), type: 'file', fileName: f.fileName, contentType: f.contentType }
					: { key: f.key.trim(), value: f.value }
			);
	}
	if (draft.assertions.length > 0) {
		saved.assertions = draft.assertions.map((a) => ({ name: a.name, kind: a.kind, target: a.target, expected: a.expected }));
	}
	if (draft.auth.type !== 'none') {
		saved.auth = { type: draft.auth.type, username: draft.auth.type === 'basic' ? draft.auth.username : '' };
	}
	if (draft.captures.length > 0) {
		saved.captures = draft.captures.map((c) => ({ variable: c.variable, source: c.source, expression: c.expression }));
	}
	// Transport options are saved only when they differ from the defaults.
	if (draft.transport.insecure) saved.insecure = true;
	if (!draft.transport.followRedirects) saved.noFollow = true;
	if (draft.transport.maxRedirects !== MAX_REDIRECTS_DEFAULT) saved.maxRedirects = draft.transport.maxRedirects;
	return saved;
}

/**
 * True when the auth type needs a secret that is not entered. Secrets are
 * never persisted, so this is how the editor tells that a restored draft
 * requires the password/token to be typed again.
 */
export function authSecretMissing(type: DraftAuthType, password: string, token: string): boolean {
	return (type === 'basic' && !password) || (type === 'bearer' && !token);
}
