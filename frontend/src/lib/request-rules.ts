// Pure rules about what the editor may send. No DOM or Wails dependencies.

import { btoaUtf8 } from './format';
import type { DraftAuthType, DraftBodyFormat } from './request-draft';

export const TIMEOUT_DEFAULT_SEC = 30;
export const TIMEOUT_MIN_SEC = 1;
export const TIMEOUT_MAX_SEC = 300;

export const MAX_REDIRECTS_DEFAULT = 10;
export const MAX_REDIRECTS_MIN = 1;
export const MAX_REDIRECTS_MAX = 50;

/** The redirect limit that will actually be sent: a whole number in [1, 50], the default for unusable input. */
export function clampMaxRedirects(value: number | null | undefined): number {
	if (typeof value !== 'number' || !Number.isFinite(value)) return MAX_REDIRECTS_DEFAULT;
	return Math.min(MAX_REDIRECTS_MAX, Math.max(MAX_REDIRECTS_MIN, Math.round(value)));
}

/**
 * The timeout that will actually be sent. A number input can yield null/NaN
 * (empty field) or out-of-range values; the default replaces unusable input
 * and everything else is clamped to [1, 300].
 */
export function clampTimeoutSec(value: number | null | undefined): number {
	if (typeof value !== 'number' || !Number.isFinite(value)) return TIMEOUT_DEFAULT_SEC;
	return Math.min(TIMEOUT_MAX_SEC, Math.max(TIMEOUT_MIN_SEC, value));
}

export interface PayloadFormField {
	key: string;
	type: 'text' | 'file';
	/** True only when a file was chosen in this session (restored drafts carry no content). */
	fileReady: boolean;
}

export interface RequestPayload<F> {
	body: string;
	bodyFormat: DraftBodyFormat;
	formFields: F[];
}

function hasBodyContent(p: RequestPayload<{ key: string }>): boolean {
	return p.bodyFormat === 'raw' ? p.body.trim() !== '' : p.formFields.some((f) => f.key.trim() !== '');
}

/** True when a draft carries a body the Body tab would show. */
export function draftHasBody(draft: { body: string; bodyFormat: DraftBodyFormat; formFields: Array<{ key: string }> }): boolean {
	return hasBodyContent(draft);
}

/** HEAD responses carry no body semantics, so a HEAD request never sends one. */
export function requestPayload<F>(method: string, payload: RequestPayload<F>): RequestPayload<F> {
	return method === 'HEAD' ? { body: '', bodyFormat: 'raw', formFields: [] } : payload;
}

/** Warning shown next to the body editor when the method does not normally carry a body. */
export function bodyWarning(method: string, payload: RequestPayload<{ key: string }>): string {
	if (!hasBodyContent(payload)) return '';
	if (method === 'GET') return 'GET with body: this body will be sent, but many servers ignore or reject it.';
	if (method === 'HEAD') return 'HEAD requests never send a body; it will be ignored.';
	return '';
}

/** Why Send must be blocked (a multipart file field without a chosen file), or '' when it may proceed. */
export function sendBlockedReason(method: string, payload: RequestPayload<PayloadFormField>): string {
	const sent = requestPayload(method, payload);
	if (sent.bodyFormat !== 'form-data') return '';
	const missing = sent.formFields.filter((f) => f.key.trim() && f.type === 'file' && !f.fileReady).map((f) => f.key.trim());
	if (!missing.length) return '';
	return `Choose a file for ${missing.map((k) => `"${k}"`).join(', ')} before sending (files are not restored with saved requests).`;
}

export interface AuthCredentials {
	type: DraftAuthType;
	username: string;
	password: string;
	token: string;
}

/**
 * Builds the header map to send. Rows with a blank name are skipped. When Auth
 * is configured (basic with a username, or bearer with a token) it takes
 * precedence over any manually entered Authorization header, whatever its case.
 */
export function buildRequestHeaders(
	rows: ReadonlyArray<{ key: string; value: string; enabled?: boolean }>,
	auth: AuthCredentials
): Record<string, string> {
	const headers: Record<string, string> = {};
	// Header names are case-insensitive: a later row replaces an earlier one with the
	// same name, so what is sent does not depend on map ordering.
	const spelled = new Map<string, string>();
	for (const h of rows) {
		const name = h.key?.trim();
		if (!name || h.enabled === false) continue;
		const lower = name.toLowerCase();
		const earlier = spelled.get(lower);
		if (earlier !== undefined) delete headers[earlier];
		spelled.set(lower, name);
		headers[name] = h.value ?? '';
	}

	let authorization = '';
	if (auth.type === 'basic' && auth.username.trim()) {
		authorization = `Basic ${btoaUtf8(`${auth.username}:${auth.password}`)}`;
	} else if (auth.type === 'bearer' && auth.token.trim()) {
		authorization = `Bearer ${auth.token}`;
	}
	if (authorization) {
		for (const name of Object.keys(headers)) {
			if (name.toLowerCase() === 'authorization') delete headers[name];
		}
		headers['Authorization'] = authorization;
	}
	return headers;
}
