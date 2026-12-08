// The request editor's state as a runes class. One shared instance (`request`)
// is imported by the editor components; tests create their own instances.
// Pure rules (clamping, HEAD body, auth headers) live in ../request-rules.ts.

import type { SendRequestInput } from '../app-client';
import { activeCaptureRules, type DraftCapture } from '../captures';
import {
	formatToKind,
	kindToFormat,
	setContentType,
	syncContentType,
	syncNotice,
	type BodyKind,
	type RawType,
} from '../body-types';
import {
	DRAFT_VERSION,
	authSecretMissing,
	type DraftAuthType,
	type DraftBodyFormat,
	type RequestDraft,
} from '../request-draft';
import {
	bodyWarning,
	buildRequestHeaders,
	clampMaxRedirects,
	clampTimeoutSec,
	MAX_REDIRECTS_DEFAULT,
	requestPayload,
	sendBlockedReason,
} from '../request-rules';
import { ensureRowIds, newKeyValueRow, newRowId, type KeyValueRow, type ParamRow } from '../rows';
import { bytesToBase64 } from '../base64';
import { buildUrlFromParams, mergeParamsFromUrl, parseQueryParams } from '../url-utils';
import { countActiveRows } from '../tab-counts';
import { draftIsDirty, draftKey, type WorkingDraft } from '../working-draft';

export interface FormFieldRow {
	id: string;
	key: string;
	value: string;
	type: 'text' | 'file';
	fileName: string;
	/** File content as base64 (see base64.ts); '' until a file is chosen. */
	fileContent: string;
	/** False until a file is chosen in this session (restored drafts carry no content). */
	fileReady: boolean;
	contentType: string;
}

export interface AssertionRuleRow {
	id: string;
	name: string;
	kind: string;
	target?: string;
	expected?: string;
}

/** A capture rule row in the editor. */
export interface CaptureRow extends DraftCapture {
	id: string;
}

export class RequestState {
	method = $state('GET');
	url = $state('');
	body = $state('');
	bodyFormat = $state<DraftBodyFormat>('raw');
	formFields = $state<FormFieldRow[]>([]);
	headers = $state<KeyValueRow[]>([newKeyValueRow('Content-Type', 'application/json')]);
	/** Set when changing the body type kept a Content-Type the user wrote; the editor offers to apply `wanted`. */
	contentTypeNotice = $state<{ message: string; wanted: string } | null>(null);
	/** What a raw body is; 'none' sends no body. Forms keep it so switching back finds the text again. */
	rawType = $state<RawType>('json');
	queryParams = $state<ParamRow[]>([]);
	variables = $state<KeyValueRow[]>([]);
	/** Bound to a number input, so it can be null/out of range while typing; see effectiveTimeout. */
	timeoutSec = $state<number | null>(30);
	sessionName = $state('');
	/** "Verify TLS" off: certificates are not checked. */
	insecure = $state(false);
	followRedirects = $state(true);
	/** Bound to a number input, so it can be null/out of range while typing; see effectiveMaxRedirects. */
	maxRedirects = $state<number | null>(MAX_REDIRECTS_DEFAULT);
	/** "New session" resets the stored session; it is never part of a draft and applies to one send. */
	sessionNew = $state(false);
	/** Selected environment name ('' = none). */
	environment = $state('');
	authType = $state<DraftAuthType>('none');
	authUsername = $state('');
	authPassword = $state('');
	authToken = $state('');
	/** Set when a restored draft asked for this auth type (its secret is never stored). */
	authRestoredType = $state<DraftAuthType | null>(null);
	assertionRules = $state<AssertionRuleRow[]>([]);
	/** Values taken from the response into variables. */
	captureRules = $state<CaptureRow[]>([]);

	effectiveTimeout = $derived(clampTimeoutSec(this.timeoutSec));
	effectiveMaxRedirects = $derived(clampMaxRedirects(this.maxRedirects));
	/** The body type shown in the selector. */
	bodyKind = $derived(formatToKind(this.bodyFormat, this.rawType));
	/** The raw body that counts: "None" has none, whatever the text area still holds. */
	effectiveBody = $derived(this.bodyFormat === 'raw' && this.rawType === 'none' ? '' : this.body);
	/** What is actually sent: HEAD never carries a body. */
	sentPayload = $derived(
		requestPayload(this.method, { body: this.effectiveBody, bodyFormat: this.bodyFormat, formFields: this.formFields })
	);
	blockedReason = $derived(
		sendBlockedReason(this.method, { body: this.effectiveBody, bodyFormat: this.bodyFormat, formFields: this.formFields })
	);
	bodyWarn = $derived(
		bodyWarning(this.method, { body: this.effectiveBody, bodyFormat: this.bodyFormat, formFields: this.formFields })
	);
	authNeedsReentry = $derived(
		this.authRestoredType !== null &&
			this.authType === this.authRestoredType &&
			authSecretMissing(this.authType, this.authPassword, this.authToken)
	);
	requestHeaders = $derived(
		buildRequestHeaders(this.headers, {
			type: this.authType,
			username: this.authUsername,
			password: this.authPassword,
			token: this.authToken,
		})
	);
	paramCount = $derived(countActiveRows(this.queryParams));
	headerCount = $derived(countActiveRows(this.headers));
	variableCount = $derived(countActiveRows(this.variables));
	assertionCount = $derived(this.assertionRules.length);
	captureCount = $derived(this.captureRules.filter((r) => r.variable.trim() !== '').length);
	/** Key of the last loaded/saved draft; null = restored unsaved work with no known clean state. */
	baseline = $state<string | null>(null);
	/** True when the editor differs from the last loaded/saved/sent draft. */
	isDirty = $derived(draftIsDirty(this.baseline, this.snapshot()));

	constructor() {
		this.markClean();
	}

	// ---- URL and query parameters ------------------------------------------

	/** The URL was edited by hand: refresh enabled parameter rows but keep disabled ones. */
	setUrl(url: string) {
		this.url = url;
		this.queryParams = ensureRowIds(mergeParamsFromUrl(url, this.queryParams));
	}

	/** A parameter row changed: rewrite the URL's query from the enabled rows. */
	rebuildUrlFromParams() {
		this.url = buildUrlFromParams(this.url, this.queryParams);
	}

	// ---- Form fields ---------------------------------------------------------

	addFormField() {
		this.formFields.push({
			id: newRowId(),
			key: '',
			value: '',
			type: 'text',
			fileName: '',
			fileContent: '',
			fileReady: false,
			contentType: '',
		});
	}

	removeFormField(id: string) {
		this.formFields = this.formFields.filter((f) => f.id !== id);
	}

	async attachFile(id: string, file: File) {
		const content = bytesToBase64(await file.arrayBuffer());
		const row = this.formFields.find((f) => f.id === id);
		if (!row) return;
		row.fileName = file.name;
		row.fileContent = content;
		row.fileReady = true;
		row.contentType = file.type || 'application/octet-stream';
	}

	// ---- Assertions ----------------------------------------------------------

	addAssertionRule(rule: { kind: string; target: string } = { kind: 'status_equals', target: '200' }) {
		this.assertionRules.push({ id: newRowId(), name: '', kind: rule.kind, target: rule.target });
	}

	addCaptureRule(rule: DraftCapture) {
		this.captureRules.push({ id: newRowId(), ...rule });
	}

	removeCaptureRule(id: string) {
		this.captureRules = this.captureRules.filter((r) => r.id !== id);
	}

	removeAssertionRule(id: string) {
		this.assertionRules = this.assertionRules.filter((r) => r.id !== id);
	}

	// ---- Draft ---------------------------------------------------------------

	snapshot(): RequestDraft {
		return {
			version: DRAFT_VERSION,
			method: this.method,
			url: this.url,
			headers: this.headers.filter((h) => h.key?.trim()).map((h) => ({ key: h.key, value: h.value, enabled: h.enabled !== false })),
			body: this.body,
			bodyFormat: this.bodyFormat,
			rawType: this.rawType,
			formFields: this.formFields.map((f) => ({
				key: f.key,
				value: f.value,
				type: f.type,
				fileName: f.fileName,
				contentType: f.contentType,
				hasFile: f.type === 'file',
			})),
			variables: this.variables.filter((v) => v.key?.trim()).map((v) => ({ key: v.key, value: v.value, enabled: v.enabled !== false })),
			timeoutSec: this.effectiveTimeout,
			sessionName: this.sessionName,
			auth: { type: this.authType, username: this.authType === 'basic' ? this.authUsername : '' },
			environment: this.environment,
			captures: this.captureRules.map((r) => ({ variable: r.variable, source: r.source, expression: r.expression })),
			transport: { insecure: this.insecure, followRedirects: this.followRedirects, maxRedirects: this.effectiveMaxRedirects },
			assertions: this.assertionRules.map((r) => ({
				name: r.name ?? '',
				kind: r.kind,
				target: r.target ?? '',
				expected: r.expected ?? '',
			})),
		};
	}

	apply(draft: RequestDraft) {
		this.method = draft.method;
		this.url = draft.url;
		this.queryParams = ensureRowIds(parseQueryParams(draft.url));
		this.body = draft.body;
		this.bodyFormat = draft.bodyFormat;
		this.rawType = draft.rawType;
		this.formFields = draft.formFields.map((f) => ({
			id: newRowId(),
			key: f.key,
			value: f.value,
			type: f.type,
			fileName: f.fileName,
			fileContent: '',
			fileReady: false,
			contentType: f.contentType,
		}));
		this.headers = draft.headers.map((h) => ({ id: newRowId(), key: h.key, value: h.value, enabled: h.enabled }));
		this.variables = draft.variables.map((v) => ({ id: newRowId(), key: v.key, value: v.value, enabled: v.enabled }));
		this.timeoutSec = draft.timeoutSec;
		this.sessionName = draft.sessionName;
		this.insecure = draft.transport.insecure;
		this.followRedirects = draft.transport.followRedirects;
		this.maxRedirects = draft.transport.maxRedirects;
		// Credentials belong to the request they were typed for: never carry
		// them over. Secrets are not persisted, so they must be re-entered.
		this.authType = draft.auth.type;
		this.authUsername = draft.auth.username;
		this.authPassword = '';
		this.authToken = '';
		this.authRestoredType = draft.auth.type === 'none' ? null : draft.auth.type;
		this.sessionNew = false;
		this.environment = draft.environment;
		this.captureRules = draft.captures.map((c) => ({ id: newRowId(), ...c }));
		this.assertionRules = draft.assertions.map((a) => ({
			id: newRowId(),
			name: a.name,
			kind: a.kind,
			target: a.target,
			expected: a.expected,
		}));
	}

	// ---- Body type -----------------------------------------------------------

	/** Switches the body type and keeps the Content-Type header in step, without overwriting one the user set. */
	setBodyKind(kind: BodyKind) {
		const from = this.bodyKind;
		this.contentTypeNotice = null;
		if (kind === from) return;
		const next = kindToFormat(kind, this.rawType);
		this.bodyFormat = next.bodyFormat;
		this.rawType = next.rawType;
		const result = syncContentType(this.headers, from, kind, (key, value) => newKeyValueRow(key, value));
		this.headers = result.headers;
		const message = syncNotice(result, kind);
		if (message && result.wanted) this.contentTypeNotice = { message, wanted: result.wanted };
	}

	/** Sets the Content-Type header (the user accepted the suggestion). */
	applyContentType(value: string) {
		this.headers = setContentType(this.headers, value, (key, v) => newKeyValueRow(key, v));
		this.contentTypeNotice = null;
	}

	// ---- Dirty tracking ------------------------------------------------------

	/** Treats `draft` (default: the current editor content) as the saved/loaded state. */
	markClean(draft: RequestDraft = this.snapshot()) {
		this.baseline = draftKey(draft);
	}

	/** Restores the working draft stored by a previous run; unsaved work stays flagged as unsaved. */
	restoreWorking(working: WorkingDraft) {
		this.apply(working.draft);
		if (working.dirty) this.baseline = null;
		else this.markClean();
	}

	// ---- Sending -------------------------------------------------------------

	/** The input for the backend call, with HEAD/timeout/auth rules applied. */
	toRequestInput(): SendRequestInput {
		const payload = this.sentPayload;
		return {
			method: this.method,
			url: this.url,
			body: payload.body,
			bodyFormat: payload.bodyFormat,
			formFields: payload.formFields,
			headers: this.requestHeaders,
			timeoutSec: this.effectiveTimeout,
			sessionName: this.sessionName,
			sessionNew: this.sessionNew,
			variables: Object.fromEntries(
				this.variables.filter((v) => v.key?.trim() && v.enabled !== false).map((v) => [v.key.trim(), v.value ?? ''])
			),
			environment: this.environment,
			insecure: this.insecure,
			noFollow: !this.followRedirects,
			maxRedirects: this.effectiveMaxRedirects,
			assertions: this.assertionRules.map((r) => ({ name: r.name, kind: r.kind, target: r.target, expected: r.expected })),
			captures: activeCaptureRules(this.captureRules),
		};
	}
}

export const request = new RequestState();
